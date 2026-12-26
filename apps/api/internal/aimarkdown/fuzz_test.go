package aimarkdown

import "testing"

func FuzzMarkdown(f *testing.F) {
	for _, s := range []string{"中文。第二句！\n下一段", "- [x] 引用 `code`\n\n~~~go\nmsg\n~~~", "[a](b)\n\n|a|b|\n|--|--|", "![x](/api/books/1/assets/2)", "> `x`\n>\t\t\t~~~"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 8192 {
			return
		}
		_ = Validate(s)
		_ = CheckSelection(s, 0, len(s))
		if p, err := Protect(s); err == nil {
			if got, err := p.Restore(p.Text()); err == nil && got != s {
				t.Fatal("改写还原改变了原始字节")
			}
		}
		if got, err := LocalLayout(s); err == nil {
			if CheckMerge(s, got, false) != nil {
				t.Fatal("本地排版改变了保护结构")
			}
		}
		if p, err := Layout(s); err == nil {
			if got, err := p.Apply(`{"edits":[{"id":1,"style":"h2"}]}`); err == nil {
				if CheckMerge(s, got, false) != nil {
					t.Fatal("排版计划改变了保护结构")
				}
			}
		}
	})
}
