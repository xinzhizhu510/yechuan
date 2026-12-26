package aimarkdown

import (
	"strings"
	"testing"
)

func TestLiteralMasks(t *testing.T) {
	const raw = "凭据\r\n  example1  \r\n*****\r\n\r\n```\r\nexample2\r\n```\r\n\r\n| 表头 |\r\n| --- |\r\n| example3 |\r\n\r\n[参考](example4)\r\n\r\nexample5\r\n"
	masked := strings.NewReplacer("example1", "*****", "example2", "*****", "example3", "*****", "example4", "*****", "example5", "*****").Replace(raw)
	want := "凭据\r\n  `*****`  \r\n*****\r\n\r\n```\r\n*****\r\n```\r\n\r\n| 表头 |\r\n| --- |\r\n| ***** |\r\n\r\n[参考](*****)\r\n\r\n`*****`\r\n"
	if got := LiteralMasks(raw, masked); got != want {
		t.Errorf("got %q want %q", got, want)
	}
	for _, tc := range []struct{ original, mask string }{
		{"*****", "*****"}, {"~~~\ntoken\n~~~", "~~~\n*****\n~~~"}, {"[链接](url)", "[链接](*****)"}, {"a\nb", "*****"}, {"原文", "原文"},
		{"| 字段 |\n| --- |\ntoken", "| 字段 |\n| --- |\n*****"},
		{"---", "*****"},
	} {
		if got := LiteralMasks(tc.original, tc.mask); got != tc.mask {
			t.Errorf("%q => %q", tc.original, got)
		}
	}
}

func TestLayoutRangeAllowsOnlyCompleteProtectedContent(t *testing.T) {
	for _, content := range []string{"```ini\nsecret=value\n```", "a | b\n--|--\n1 | 2", "https://private.example/a?signature=x", "[文件](path)", "`command`"} {
		body := "说明\n\n" + content + "\n\n结束"
		start := strings.Index(body, content)
		end := start + len(content)
		if CheckSelection(body, start, end) == nil {
			t.Error("普通改写必须包含正文")
		}
		if err := CheckLayoutRange(body, start, end); err != nil {
			t.Errorf("完整脱敏 %q %v", content, err)
		}
		for _, r := range [][2]int{{start, start}, {start + 1, end}, {start, end - 1}, {0, 1}, {-1, 2}, {start, len(body) + 1}} {
			if err := CheckLayoutRange(body, r[0], r[1]); err == nil {
				t.Errorf("接受不完整选区 %q %v", content, r)
			}
		}
	}
	if CheckLayoutRange("   ", 0, 3) == nil {
		t.Error("不允许纯空白")
	}
}
