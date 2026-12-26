package storage

import (
	"errors"
	"testing"
)

func TestMigrationStateTransitions(t *testing.T) {
	for _, tc := range []struct {
		status            string
		succeeded, failed int64
		want              string
	}{
		{Running, 1, 1, Running},
		{Cancelling, 0, 0, Cancelled},
		{Cancelling, 1, 1, Cancelled},
		{Running, 3, 0, Completed},
		{Running, 2, 1, Partial},
		{Running, 0, 3, Failed},
		{Cancelling, 3, 0, Completed},
		{Cancelling, 2, 1, Partial},
	} {
		job := Migration{Status: tc.status, MigrationTotals: MigrationTotals{TotalFiles: 3}, Succeeded: tc.succeeded, Failed: tc.failed}
		if got := job.finalStatus(); got != tc.want {
			t.Fatalf("%v 状态计算得到 %s", tc, got)
		}
	}
}

func TestMigrationIndependentOfWriteDriver(t *testing.T) {
	cfg := Config{Driver: "mysql", Bucket: "test-1250000000", Region: "ap-guangzhou", Prefix: "migration", SecretID: "demo", SecretKey: "example"}
	job := Migration{Bucket: cfg.Bucket, Region: cfg.Region, Prefix: cfg.Prefix, Version: 0, Source: "mysql", Target: "cos"}
	store, err := job.destination(Settings{Config: cfg})
	if err != nil || store.writeCOS || store.client == nil {
		t.Fatal("应保留默认写入方式和已有的 COS 访问能力")
	}
	cfg.Prefix += "/"
	if _, err := job.destination(Settings{Config: cfg}); err != nil {
		t.Fatal("前缀末尾的斜线不改变实际存储目录")
	}
	for _, change := range []func(*Settings){
		func(s *Settings) { s.Version++ },
		func(s *Settings) { s.Config.Bucket = "other-1250000000" },
		func(s *Settings) { s.Config.Region = "ap-shanghai" },
		func(s *Settings) { s.Config.Prefix = "different" },
		func(s *Settings) { s.Config.SecretKey = "" },
	} {
		settings := Settings{Config: cfg}
		change(&settings)
		if _, err := job.destination(settings); !errors.Is(err, ErrMigrationConfig) {
			t.Fatal("重启变更了既定存储位置，禁止继续写入")
		}
	}
	for _, v := range []struct {
		source, target string
		valid          bool
	}{
		{"mysql", "cos", true}, {"cos", "mysql", true}, {"mysql", "mysql", false}, {"cos", "cos", false}, {"", "mysql", false}, {"oss", "cos", false},
	} {
		if validDirection(v.source, v.target) != v.valid {
			t.Fatal(v)
		}
	}
}

func TestMigrationSanitizedErrors(t *testing.T) {
	for err, want := range map[error]string{
		ErrIntegrity: "file_integrity", ErrSourceChanged: "source_changed", ErrUnavailable: "file_storage_unavailable",
		ErrMigrationConfig: "storage_config_changed", errors.New("secret SQL details"): "file_migration_failed",
	} {
		if code := moveFailureCode(err); code != want {
			t.Fatalf("错误分类为 %s，期望 %s", code, want)
		}
	}
}
