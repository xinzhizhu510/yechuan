package aimarkdown

import "testing"

func TestCheckMerge(t *testing.T) {
	for _, tc := range []struct {
		before, after string
		allowCode, ok bool
	}{
		{"a `x`", "b `x`", false, true},
		{"a `x`", "b `y`", false, false},
		{"[a] 中间 (/team)", "[a](/team)", false, false},
		{"[a] 中间 (/team)", "[a](/team)", true, false},
		{"a [文件](path)", "b ![文件](path)", true, false},
		{"a [文件](path)", "b [文件](path)[文件](path)", true, false},
		{"[A](path)", "[A](path)\n\n```html\n<img src='x'>\n```", true, true},
		{"```go\nx\n```", "col | val\n---|---\n`x` | 1", true, true},
		{"col | val\n---|---\n`x` | 1", "col | val\n---|---\n`x` | 2", false, false},
		{"a", "col | val\n---|---\n[图](url) | 1", true, false},
		{"a", "<img src='x'>", true, false},
		{"a", "请访问 https://example.test", true, false},
		{"[doc]: /secret", "请看 [doc]\n\n[doc]: /secret", true, false},
		{"[doc]: /secret", "请看 [doc]\n\n[doc]: /secret", false, false},
		{"[文档][doc]\n\n[doc]: /secret", "文档", true, true},
		{"[文档][doc]\n\n[doc]: /secret", "[文档][doc]\n\n[doc]: /other", true, false},
	} {
		if err := CheckMerge(tc.before, tc.after, tc.allowCode); (err == nil) != tc.ok {
			t.Errorf("%q => %q, allowCode=%v got %v, want ok=%v", tc.before, tc.after, tc.allowCode, err, tc.ok)
		}
	}
}
