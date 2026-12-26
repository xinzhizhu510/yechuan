package transfer

import (
	"strings"
	"testing"
	"time"

	"yechuan/internal/core"
)

func TestPreviewBindsUserSourceAndExpiry(t *testing.T) {
	var key previewKey
	book := core.ID()
	now := time.Unix(1800000000, 0)
	token := key.sign("account", "中文.md", "same", book, now)
	if got, err := key.verify("account", "中文.md", "same", token, now.Add(899*time.Second)); err != nil || got != book {
		t.Fatal("有效预览不能确认")
	}
	for _, in := range []struct {
		user, name, hash, token string
		when                    time.Time
	}{
		{"other", "中文.md", "same", token, now},
		{"account", "另一份.md", "same", token, now},
		{"account", "中文.md", "changed", token, now},
		{"account", "中文.md", "same", token + "x", now},
		{"account", "中文.md", "same", token, now.Add(-time.Second)},
		{"account", "中文.md", "same", token, now.Add(900 * time.Second)},
	} {
		if _, err := key.verify(in.user, in.name, in.hash, in.token, in.when); err == nil {
			t.Fatal("预览未绑定账号、原件和时效")
		}
	}
}

func TestMigrationLinksAndWarnings(t *testing.T) {
	const content = "[目次](/project/20/doc/52/)\n[同级](./目录/原稿-52.md)\n[文档](/doc/52/)\n[丢失](/doc/999/)\n[资料](./media/表格%20A.csv)\n[同一资料](/media/表格%20A.csv)\n![外链](https://assets.example.org/file.png)\n[网页](https://example.org)\n\n```md\n![例子](./media/never.png)\n```\n\n[旧工作台](#book/abc/123)\n[原文件](/api/books/abc/assets/123)\n[坏地址](bad%xx)\n[未知](unknown.pdf)"
	a := &archive{Format: "mrdoc", Files: map[string][]byte{"media/表格 A.csv": []byte("a,b"), "media/never.png": []byte("sample")}, Entries: []entry{
		{Path: "概述.md", Kind: "doc", Parent: -1, Title: "概述", Body: content},
		{Path: "目录/原稿-52.md", Kind: "doc", Parent: 0, SourceID: "52", Title: "原稿", Body: "[同一资源](../media/表格%20A.csv)"},
	}}
	id := core.ID()
	p, err := buildPlan(t.Context(), a, "test.zip", "hash", id)
	if err != nil {
		t.Fatal(err)
	}
	body := p.nodes[0].Body
	if strings.Count(body, "#book/"+id+"/"+p.nodes[1].ID) != 3 || !strings.Contains(body, "https://example.org") || strings.Contains(body, "abc/") || !strings.Contains(body, "![例子](./media/never.png)") {
		t.Fatalf("目标链接转换不符 %s", body)
	}
	if p.report.Assets != 1 || len(p.assets) != 1 || p.assets[0].NodeID != p.nodes[0].ID || strings.Count(body, p.assets[0].ID) != 2 || !strings.Contains(p.nodes[1].Body, p.assets[0].ID) {
		t.Fatal("同一相对和绝对资源未复用")
	}
	codes := map[string]bool{}
	for _, note := range p.report.Issues {
		codes[note.Code] = true
	}
	for _, code := range []string{"unused_file", "missing_resource", "invalid_link", "workspace_link", "external_image", "missing_document_link"} {
		if !codes[code] {
			t.Errorf("报告缺少 %s", code)
		}
	}
}
func TestMrDocMarkdownImage(t *testing.T) {
	a := previewArchive(t, "mrdoc.yaml", "project_name: 图示\ntoc:\n- file: 名称-1.md\n  name: 名称\n", "名称-1.md", "<img src=\"./media/中文 图.png\" alt=\"说明\" width=\"12\">\n\n`<img src=\"./media/missing.png\">`", "media/中文 图.png", "data")
	p, err := buildPlan(t.Context(), a, "test.zip", "hash", core.ID())
	if err != nil {
		t.Fatal(err)
	}
	if len(p.assets) != 1 || !strings.Contains(p.nodes[0].Body, "![说明](</api/books/") || !strings.Contains(p.nodes[0].Body, "`<img src=") {
		t.Fatalf("图片未被正确转换，%q", p.nodes[0].Body)
	}
}
