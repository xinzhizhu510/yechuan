package connector

import (
	"context"
	"encoding/base64"
	"slices"
	"strings"
	"testing"

	"yechuan/internal/core"
	"yechuan/internal/search"
)

func TestDocumentToolRestrictions(t *testing.T) {
	space, book, uid := core.ID(), core.ID(), core.ID()
	c := Connection{Scopes: []Target{{space, book, "allowed"}, {space, core.ID(), ""}, {core.ID(), book, ""}}, Permissions: []string{"create"}}
	in := Request{SpaceID: space, BookID: book}
	if got := documentRoots(c, in); !slices.Equal(got, []string{"allowed"}) {
		t.Fatalf("串用了其他文集或其他空间的授权 %+v", got)
	}
	for _, tool := range []string{"get_document", "get_history", "search", "find_similar", "append_document", "create_folder", "prepare_update", "prepare_publish", "delete_document"} {
		if documentAccess(c, tool, 0) {
			t.Errorf("创建权限包含了 %s", tool)
		}
	}
	if !documentAccess(c, "save_record", 0) || documentAccess(c, "save_record", 1) {
		t.Fatal("附件上传权限应独立验证")
	}
	c.Permissions = append(c.Permissions, "upload", "append", "update")
	if !documentAccess(c, "save_record", 1) || !documentAccess(c, "append_document", 1) || documentAccess(c, "prepare_update", 1) {
		t.Fatal("附件仅支持新建与追加")
	}
	if _, err := RunDocument(core.WithSpace(context.Background(), uid), nil, core.User{ID: uid}, c, "save_record", in, nil, false); err == nil {
		t.Fatal("未校验事务绑定空间")
	}
}

func TestExternalRedaction(t *testing.T) {
	token := "yc_mcp_" + strings.Repeat("0", 64)
	masked, n, err := sanitizeText("MYSQL_PASSWORD=exampleSecret\n" + token)
	if err != nil || n != 2 || strings.Contains(masked, "exampleSecret") || strings.Contains(masked, token) {
		t.Fatalf("敏感值未脱敏，数量 %d 错误 %v", n, err)
	}
	again, count, err := sanitizeText(masked)
	if err != nil || again != masked || count != 0 {
		t.Fatal("已脱敏的确认稿应可重复校验")
	}
	for _, s := range []string{"-----BEGIN PRIVATE KEY-----\nprivate\n-----END PRIVATE KEY-----", "-----BEGIN RSA PRIVATE KEY-----", "-- MySQL dump 10.13"} {
		if got, _, err := sanitizeText(s); err == nil || got != "" {
			t.Error("未拦截私钥或数据库导出")
		}
	}
}

func TestStagedFileChecks(t *testing.T) {
	file := func(name, s string) Asset {
		return Asset{Name: name, Data: base64.StdEncoding.EncodeToString([]byte(s))}
	}
	for _, a := range []Asset{{Name: "invalid", Data: "!"}, file("../x", "x"), file("x", ""), file("private.pem", "x"), file(".env.production", "x"), file("log.txt", "-----BEGIN PRIVATE KEY-----")} {
		if _, _, err := SanitizeAsset(a); err == nil {
			t.Error("误接收不安全文件")
		}
	}
	a, count, err := SanitizeAsset(file("日志.txt", "api_key=secret123"))
	if err != nil || count != 1 || a != file("日志.txt", "api_key=*****") {
		t.Errorf("日志脱敏数量 %d 错误 %v", count, err)
	}
}

func TestDocumentSimilarity(t *testing.T) {
	f := similarity("MySQL 迁移检查清单", "完整的排查记录")
	for _, pair := range []struct {
		title, body string
		want        bool
	}{
		{"mysql迁移检查清单", "", true}, {"MySQL 迁移检查清单（更新）", "", true}, {"其他标题", "完整的排查记录", true},
		{"PostgreSQL 容器时间设置", "另一篇", false}, {"My", "", false},
	} {
		if _, ok := f(pair.title, pair.body); ok != pair.want {
			t.Errorf("查重 %s 的结果应为 %t", pair.title, pair.want)
		}
	}
	if _, ok := similarity("C++", "")("C#", ""); ok {
		t.Error("技术符号不应被抹去")
	}
}

func TestScopedSearchMatches(t *testing.T) {
	if _, err := search.DocumentMatcher(""); err == nil {
		t.Fatal("不应使用空词")
	}
	for _, q := range []string{"shujuku", "数据库", "sjk", "MySQLl"} {
		find, err := search.DocumentMatcher(q)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := find("数据库迁移", "MySQL"); !ok {
			t.Errorf("未匹配 %q", q)
		}
	}
}
