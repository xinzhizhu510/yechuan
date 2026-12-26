package aimarkdown

import (
	"strings"
	"testing"
)

func TestApplyLayout(t *testing.T) {
	for _, tc := range []struct{ source, edits, want string }{
		{"部署流程\n启动服务", `{"edits":[{"id":1,"style":"h2"},{"id":2,"style":"bullet"}]}`, "## 部署流程\n\n- 启动服务"},
		{"2026 年上线计划\n导入 12.5 GB 文档\n校验 36 个附件\n注意回滚\n记录日志\n结束",
			`{"edits":[{"id":1,"style":"h1"},{"id":2,"style":"ordered"},{"id":3,"style":"ordered"},{"id":4,"style":"quote"},{"id":5,"style":"quote"}]}`,
			"# 2026 年上线计划\n\n1. 导入 12.5 GB 文档\n2. 校验 36 个附件\n\n> 注意回滚\n> 记录日志\n\n结束"},
		{"##   旧标题\n正文第一句。第二句！“是否发布？”最后一句。\n下一段", `{"edits":[{"id":1,"style":"h3"},{"id":3,"style":"break"},{"id":5,"style":"break"},{"id":6,"style":"paragraph"}]}`, "### 旧标题\n\n正文第一句。\n\n第二句！“是否发布？”\n\n最后一句。\n\n下一段"},
		{"Version 1.2.0. Run `setup`. Then [check](local).", `{"edits":[{"id":3,"style":"break"}]}`, "Version 1.2.0. Run `setup`.\n\nThen [check](local)."},
		{"开始\r\n加载 `1.0`\r\n检查 [附件](a/b)\r\n", `{"edits":[{"id":1,"style":"h1"},{"id":2,"style":"bullet"},{"id":3,"style":"bullet"}]}`, "# 开始\r\n\r\n- 加载 `1.0`\r\n- 检查 [附件](a/b)\r\n"},
		{"重复\n重复\n重复", `{"edits":[{"id":2,"style":"quote"}]}`, "重复\n\n> 重复\n\n重复"},
	} {
		p, err := Layout(tc.source)
		if err != nil {
			t.Errorf("%q: %v", tc.source, err)
			continue
		}
		got, err := p.Apply(tc.edits)
		if err != nil || got != tc.want {
			t.Errorf("%q: got %q %v, want %q, parts %#v", tc.source, got, err, tc.want, p.parts)
		}
	}
}

func TestLayoutProtectsMarkdown(t *testing.T) {
	private := []string{"secretCode", "secretCmd", "secretTable", "secretAttachment", "secretDestination", "secretList", "secretQuote"}
	source := "说明\n执行 `secretCmd`。再看 ![图片](secretAttachment) 和 [资料](secretDestination)。\n" +
		"```go\nsecretCode\n\n\n```\n\n" +
		"| 名称 | 值 |\n|:--|--:|\n| secretTable | 13 |\n\n" +
		"- [x] secretList\n  - 子任务\n\n> secretQuote\n"
	p, err := Layout(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range private {
		if strings.Contains(p.Prompt(), s) {
			t.Errorf("prompt contained %q", s)
		}
	}
	got, err := p.Apply(`{"edits":[{"id":1,"style":"h2"}]}`)
	want := "## 说明\n\n" + strings.Replace(strings.TrimPrefix(source, "说明\n"), "\n```go", "\n\n```go", 1)
	if err != nil || got != want {
		t.Errorf("got %q %v, want %q", got, err, want)
	}
}

func TestLayoutRejectsUntrustedOutput(t *testing.T) {
	p, err := Layout("简介\n正文。第二句。\n\n- 固定列表")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		``, `{}`, `null`, `{"edits":null}`, `{"text":"替换稿"}`, `{"edits":[]}附加说明`,
		`{"edits":[{"id":1,"style":"h2","text":"篡改正文"}]}`,
		`{"edits":[{"id":1,"id":2,"style":"h2"}]}`,
		`{"edits":[{"id":1,"style":"h1","style":"h2"}]}`,
		`{"edits":[],"edits":[]}`,
		`{"Edits":[]}`,
		`{"edits":[{"id":1,"style":"h2"},{"id":1,"style":"h2"}]}`,
		`{"edits":[{"id":2,"style":"h2"},{"id":1,"style":"h2"}]}`,
		`{"edits":[{"id":0,"style":"h2"}]}`,
		`{"edits":[{"id":9,"style":"h2"}]}`,
		`{"edits":[{"id":1,"style":"h7"}]}`,
		`{"edits":[{"id":1,"style":"break"}]}`,
		`{"edits":[{"id":3,"style":"ordered"}]}`,
		`{"edits":[{"id":4,"style":"h2"}]}`,
		`{"edits":[{"id":"1","style":"h2"}]}`,
	} {
		if result, err := p.Apply(bad); err == nil || result != "" {
			t.Errorf("accepted %q => %q", bad, result)
		}
	}
}

func TestLocalLayout(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{"#   指南\n正文  \n换行\n\n\n\n## 步骤\n- 一\n- 二\n", "# 指南\n\n正文  \n换行\n\n## 步骤\n\n- 一\n- 二\n"},
		{"\r\n# 标题\r\n内容\r\n\r\n\r\n更多\r\n", "\r\n# 标题\r\n\r\n内容\r\n\r\n更多\r\n"},
		{"标题\n====\n段落\n***\n下一段", "标题\n====\n\n段落\n\n***\n\n下一段"},
		{"前文\n~~~bash\n\n\nrun\n~~~\n后文", "前文\n\n~~~bash\n\n\nrun\n~~~\n\n后文"},
		{"看 [引用][doc]\n\n[doc]: /private\n", "看 [引用][doc]\n\n[doc]: /private\n"},
		{"普通行\n二行。三句？\n", "普通行\n二行。三句？\n"},
		{"\n\n", "\n\n"},
		{"", ""},
	} {
		got, err := LocalLayout(tc.source)
		if err != nil || got != tc.want {
			t.Errorf("%q: got %q %v, want %q", tc.source, got, err, tc.want)
		}
		if again, err := LocalLayout(got); err != nil || again != got {
			t.Errorf("non-idempotent %q => %q %v", got, again, err)
		}
	}
}
