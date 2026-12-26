package aimarkdown

import (
	"strings"
	"testing"
)

func TestMask(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"使用``a`b``和` x `", "使用⟦YC1⟧和⟦YC2⟧"},
		{"见[手册](https://example.com/a(b) \"私有标题\")，![图片](/api/books/id/assets/x)", "见⟦YC1⟧，⟦YC2⟧"},
		{"示例[![图片](img)](path) 及 <https://example.org>", "示例⟦YC1⟧ 及 ⟦YC2⟧"},
		{"看[手册][doc]\n\n[doc]: /server\n    \"title\"\n", "看⟦YC1⟧\n\n⟦YC2⟧\n"},
		{"步骤\n~~~go\nprivate\n~~~\n然后", "步骤\n⟦YC1⟧\n然后"},
		{"开始\n\n    隐藏\n    代码\n\n完成", "开始\n\n⟦YC1⟧\n\n完成"},
		{"开始\r\n```\r\nx\r\n```\r\n完成", "开始\r\n⟦YC1⟧\r\n完成"},
		{"说明\n> ```go\n> 示例\n> ```\n下文", "说明\n⟦YC1⟧\n下文"},
		{"前文\n\n| 命令 | 链接 |\n| :-- | --: |\n| `x` | [图](url) |\n\n后文", "前文\n\n⟦YC1⟧\n\n后文"},
		{"前文\n\na|b\n---|---\n", "前文\n\n⟦YC1⟧\n"},
		{"前文\n<div title='秘密'>\nx\n</div>\n\n后文", "前文\n⟦YC1⟧\n\n后文"},
		{"访问 https://private.local/a?key=abc 或 /api/books/id/assets/a.png。", "访问 ⟦YC1⟧ 或 ⟦YC2⟧。"},
	} {
		p, err := Protect(tc.src)
		if err != nil {
			t.Errorf("Protect(%q) = %v", tc.src, err)
			continue
		}
		if got := p.Text(); got != tc.want {
			t.Errorf("Protect(%q) = %q, want %q", tc.src, got, tc.want)
		}
		if got, err := p.Restore(p.Text()); err != nil || got != tc.src {
			t.Errorf("Restore = %q %v, want %q", got, err, tc.src)
		}
	}
}

func TestProtectionFailure(t *testing.T) {
	for _, src := range []string{"⟦YC1⟧", "`⟦YC9⟧`", string([]byte{0xff}), "bad\x00"} {
		if _, err := Protect(src); err == nil {
			t.Errorf("accepted %q", src)
		}
	}
	p, err := Protect("参考[链接](example)及`code`。")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := p.Restore("可见⟦YC1⟧与⟦YC2⟧。"); err != nil || got != "可见[链接](example)与`code`。" {
		t.Fatalf("%q %v", got, err)
	}
	for _, candidate := range []string{
		"⟦YC1⟧", "⟦YC1⟧⟦YC1⟧⟦YC2⟧", "⟦YC2⟧⟦YC1⟧", "⟦YC1⟧⟦YC2⟧⟦YC3⟧",
		"!⟦YC1⟧⟦YC2⟧", "\\⟦YC1⟧⟦YC2⟧", "[⟦YC1⟧](new)⟦YC2⟧", "⟦YC1⟧`⟦YC2⟧`",
		"⟦YC1⟧⟦YC2⟧<img src='x'>", "⟦YC1⟧⟦YC2⟧[新](path)", "⟦YC1⟧⟦YC2⟧\n```",
	} {
		if _, err := p.Restore(candidate); err == nil {
			t.Errorf("accepted %q", candidate)
		}
	}
}

func TestValidate(t *testing.T) {
	for _, s := range []string{"`<div>`", "```html\n<script>x</script>\n```", "x < y", "# 教程\n\n1. 初始化\n2. 运行"} {
		if err := Validate(s); err != nil {
			t.Errorf("%q: %v", s, err)
		}
	}
	for _, s := range []string{"[链接](javascript:alert(1))", "![](data:x)", "<script>", "[文档](/internal)", "[ref]: /path", "⟦YC1⟧", "https://example.com", "a|b\n--|--\n[图](url)|x"} {
		if err := Validate(s); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestSelection(t *testing.T) {
	for _, blocked := range []string{"`秘密`", "[文件](path)", "```go\nx\n```", "a|b\n--|--\n1|2", "![](img)", "~~~\nx\n~~~"} {
		s := "前文\n\n" + blocked + "\n\n后文"
		from := strings.Index(s, blocked)
		to := from + len(blocked)
		for _, selection := range [][2]int{{from + 1, from + 1}, {from, to - 1}, {from + 1, to}, {from, to}, {1, from}, {2, 0}, {-1, 0}, {0, len(s) + 1}} {
			if err := CheckSelection(s, selection[0], selection[1]); err == nil {
				t.Errorf("accepted %v in %q", selection, s)
			}
		}
		for _, selection := range [][2]int{{0, from}, {from, from}, {0, to}, {0, len(s)}, {to, len(s)}} {
			if err := CheckSelection(s, selection[0], selection[1]); err != nil {
				t.Errorf("%v in %q: %v", selection, s, err)
			}
		}
	}
}

func TestSelectionRequiresStandaloneProtection(t *testing.T) {
	const excerpt = "参考 [文档][私人引用]"
	body := excerpt + "\n\n[私人引用]: /private"
	if err := CheckSelection(body, 0, len(excerpt)); err == nil {
		t.Fatal("截去引用定义后原链接会变成普通文字")
	}
	if err := CheckSelection(body, 0, len(body)); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"~~~go\n未闭合", "a|b\n--|--\n1|2", "    命令"} {
		if err := CheckSelection(s, len(s), len(s)); err == nil {
			t.Error("块内行尾不能直接续写")
		}
	}
	if err := CheckSelection("ab\r\ncd", 3, 3); err == nil {
		t.Error("不允许截断 CRLF")
	}
}
