package transfer

import (
	"strings"
	"testing"
)

func TestArchiveLinksKeepSource(t *testing.T) {
	for _, tt := range [][2]string{
		{"[a](a.md)", "[a](new)"},
		{"[a.md](a.md `a.md`)", "[a.md](a.md `a.md`)"},
		{"[a](a.md \"a.md\") and [b](a.md)\r\n", "[a](new \"a.md\") and [b](new)\r\n"},
		{"[a](<a.md>)", "[a](<new>)"},
		{"`[a](a.md)`\n\n```\n[a](a.md)\n```\n\n[a](a.md)", "`[a](a.md)`\n\n```\n[a](a.md)\n```\n\n[a](new)"},
		{"[a][] and [a] and ![b][a]\n\n[a]: a.md\n[ignored]: a.md", "[a][] and [a] and ![b][a]\n\n[a]: new\n[ignored]: a.md"},
		{"![封面](x.png)\n\n[a](a.md)", "![封面](image)\n\n[a](new)"},
		{"[![封面](x.png)](a.md)", "[![封面](image)](new)"},
	} {
		got := rewriteLinks(tt[0], func(s string, image bool) string {
			if image && strings.HasSuffix(s, ".png") {
				return "image"
			}
			if s == "a.md" {
				return "new"
			}
			return s
		})
		if got != tt[1] {
			t.Errorf("重写 %q 得到 %q，预期 %q", tt[0], got, tt[1])
		}
	}
}
