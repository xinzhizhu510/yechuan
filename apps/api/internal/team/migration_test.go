package team

import (
	"encoding/json"
	"strings"
	"testing"

	"yechuan/internal/storage"
)

func TestMigrationPagination(t *testing.T) {
	q, err := migrationPagination("")
	if err != nil || q.Page != 1 || q.Size != 20 {
		t.Fatal("缺省分页应从第 1 页开始")
	}
	q, err = migrationPagination("page=4&pageSize=100")
	if err != nil || q.Page != 4 || q.Size != 100 {
		t.Fatal("有效分页被拒绝")
	}
	for _, bad := range []string{"page=0", "pageSize=101", "pageSize=0", "page=1&page=2", "keyword=abc", "target=cos", "page=a", "page=%zz"} {
		if _, err := migrationPagination(bad); err == nil {
			t.Fatalf("不应接受 %q", bad)
		}
	}
}

func TestMigrationResponse(t *testing.T) {
	job := storage.Migration{ID: "abc", Version: 0, Source: "cos", Target: "mysql", Status: storage.Running,
		Bucket: "private-bucket", Region: "private-region", Prefix: "private-prefix",
		MigrationTotals: storage.MigrationTotals{Assets: 4, Imports: 2, TotalBytes: 200, TotalFiles: 6},
		Succeeded:       1, Failed: 1, MovedBytes: 40}
	b, err := json.Marshal(describeMigration(job))
	if err != nil || strings.Contains(string(b), "private-") {
		t.Fatal("任务响应包含内部位置信息")
	}
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]any{
		"assets": float64(4), "imports": float64(2), "totalBytes": float64(200), "remaining": float64(4), "movedBytes": float64(40),
		"status": "running", "retryOf": "", "finishedAt": nil, "version": float64(0),
	} {
		if value, ok := got[key]; !ok || value != want {
			t.Fatalf("不正确的响应字段 %s", key)
		}
	}
}
