package team

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"yechuan/internal/storage"
)

func TestStorageCredentials(t *testing.T) {
	version := uint32(4)
	cfg := storage.Config{Driver: "cos", Bucket: "docs-1250000000", Region: "ap-guangzhou", Prefix: "docs", SecretID: "private-id", SecretKey: "private-key", SessionToken: "private-token"}
	saved := storage.Settings{Config: cfg, Version: version}
	out, err := json.Marshal(describeStorage(saved))
	if err != nil || strings.Contains(string(out), "private-") || strings.Contains(string(out), "secret") {
		t.Fatal("响应不应包含凭据")
	}
	in := storageRequest{Version: &version, Driver: "mysql"}
	next, err := in.candidate(saved, false)
	if err != nil || next.Driver != "mysql" || next.SecretKey != cfg.SecretKey || next.SessionToken != cfg.SessionToken {
		t.Fatal("切回 MySQL 必须保留已保存凭据")
	}
	if _, err := in.candidate(saved, true); err == nil {
		t.Fatal("不能测试 MySQL")
	}
	in = storageRequest{Version: &version, Driver: "cos", Bucket: cfg.Bucket, Region: cfg.Region}
	next, err = in.candidate(saved, true)
	if err != nil || next.Prefix != "yechuan" || next.SecretID != cfg.SecretID || next.SessionToken != cfg.SessionToken {
		t.Fatal("空输入应沿用整组已有凭据")
	}
	in.SecretKey = "new-key"
	if _, err := in.candidate(saved, true); err == nil {
		t.Fatal("不允许将新密钥和旧 ID 拼接")
	}
	in.SecretID = "new-id"
	next, err = in.candidate(saved, false)
	if err != nil || next.SessionToken != "" || next.SecretID != in.SecretID || next.SecretKey != in.SecretKey {
		t.Fatal("更换为长期密钥须同时清除临时令牌")
	}
	version++
	if _, err := in.candidate(saved, false); !errors.Is(err, storage.ErrSettingsConflict) {
		t.Fatal("版本过期应拒绝变更")
	}
}
