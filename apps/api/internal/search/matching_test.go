package search

import (
	"net/url"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func withMode(t *testing.T, input, mode string) query {
	t.Helper()
	q, err := parseQuery("q=" + url.QueryEscape(input) + "&mode=" + mode)
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func TestMatchingModes(t *testing.T) {
	for _, invalidMode := range []string{"", "near", "fuzzy&mode=exact"} {
		if _, err := parseQuery("q=foo&mode=" + invalidMode); err == nil {
			t.Fatalf("不应接受模式 %q", invalidMode)
		}
	}
	for _, tc := range []struct{ mode, input, text, method, highlight string }{
		{"exact", "zjtx", "组件通信指南", "", ""},
		{"smart", "zjtx", "组件通信指南", "pinyin", "组件通信"},
		{"smart", "zjtx", "先看组件通信和 ZJTX", "exact", "ZJTX"},
		{"smart", "ZUJIANtongxin", "阅读组件通信指南", "pinyin", "组件通信"},
		{"pinyin", "Vue3zujian", "K Vue3 组件", "pinyin", "Vue3 组件"},
		{"pinyin", "vuezj", "Vue 组件", "pinyin", "Vue 组件"},
		{"pinyin", "前端KF", "前端开发文集", "pinyin", "前端开发"},
		{"pinyin", "chongqing", "重庆旅行", "pinyin", "重庆"},
		{"pinyin", "yinhang", "银行账单", "pinyin", "银行"},
		{"pinyin", "yin", "银行账单", "pinyin", "银"},
		{"pinyin", "iha", "银行账单", "", ""},
		{"pinyin", "zj", "组\n件", "", ""},
		{"pinyin", "zj", "组" + strings.Repeat(" ", 25) + "件", "", ""},
		{"pinyin", "zj", "组-件", "", ""},
		{"pinyin", "qiluyanlian", "栖鹭演练", "pinyin", "栖鹭演练"},
		{"pinyin", "z", "组件通信", "", ""},
		{"fuzzy", "zujian", "组件通信指南", "", ""},
		{"fuzzy", "组件通迅", "学习组件通信指南", "fuzzy", "组件通信"},
		{"fuzzy", "组件信通", "学习组件通信指南", "fuzzy", "组件通信"},
		{"fuzzy", "组件通通信", "学习组件通信指南", "fuzzy", "组件通信"},
		{"fuzzy", "组件信指南", "学习组件通信指南", "fuzzy", "组件通信指南"},
		{"fuzzy", "组牛", "组件", "", ""},
		{"fuzzy", "祖间通迅", "组件通信", "", ""},
		{"fuzzy", "组牛通信", "组件\n通信", "", ""},
		{"fuzzy", "commponent", "UI Component", "fuzzy", "Component"},
		{"fuzzy", "compnent", "UI Component", "fuzzy", "Component"},
		{"fuzzy", "compnoent", "UI Component", "fuzzy", "Component"},
		{"smart", "componebt", "UI Component", "fuzzy", "Component"},
		{"smart", "componebt", "UI ComponentName", "", ""},
		{"pinyin", "componebt", "UI Component", "", ""},
		{"smart", "Vae", "Vue", "", ""},
		{"smart", "C++", "C+#", "", ""},
		{"smart", "C++", "C++", "exact", "C++"},
		{"smart", "50%_A", "50%_B", "", ""},
		{"smart", "name_id", "name_im", "", ""},
		{"smart", `"zujian"`, "组件", "", ""},
		{"smart", `"组件通迅"`, "组件通信", "", ""},
		{"smart", "组件 -tongxin", "组件通信", "exact", "组件"},
		{"smart", "组件 -通信", "组件通信", "", ""},
	} {
		q := withMode(t, tc.input, tc.mode)
		m, ok := q.matchVersion(tc.text, "", evidence{})
		if ok != (tc.method != "") || m.Mode != tc.method || ok && !slices.Equal(m.Highlights, []string{tc.highlight}) {
			t.Errorf("%+v 得到 %+v, %v", tc, m, ok)
		}
	}
}

func TestSmartSearchAcrossFields(t *testing.T) {
	q := withMode(t, "zujian", "smart")
	body := strings.Repeat("文🌊", 100) + "\n\nKK 组件通信\n" + strings.Repeat("更多", 200)
	m, ok := q.matchVersion("指南", "", q.inspect(body, true))
	if !ok || m.Mode != "pinyin" || m.Field != "body" || m.Line != 3 || !strings.Contains(m.Snippet, "组件") || utf8.RuneCountInString(m.Snippet) > 182 || !slices.Equal(m.Highlights, []string{"组件"}) {
		t.Fatalf("拼音正文摘要不正确 %+v", m)
	}
	m, ok = q.matchVersion("组件", "", q.inspect("Zujian", true))
	if !ok || m.Mode != "exact" || m.Field != "body" || !slices.Equal(m.Highlights, []string{"Zujian"}) {
		t.Fatalf("字面正文应优先于拼音标题 %+v", m)
	}
	q = withMode(t, "Vue zj componebt", "smart")
	m, ok = q.matchVersion("Vue", "前端/组件", q.inspect("Component", true))
	if !ok || m.Mode != "fuzzy" || !slices.Equal(m.Highlights, []string{"Vue", "组件", "Component"}) {
		t.Fatalf("多词跨字段命中不正确 %+v", m)
	}
	hits := []hit{
		{NodeID: "a", Matches: []match{{Field: "title", Mode: "fuzzy"}}},
		{NodeID: "b", Matches: []match{{Field: "path", Mode: "exact"}}},
		{NodeID: "c", Matches: []match{{Field: "title", Mode: "pinyin"}}},
		{NodeID: "d", Matches: []match{{Field: "title", Mode: "fuzzy"}, {Field: "body", Mode: "exact"}}},
	}
	q.size = 1
	for i, id := range []string{"d", "b", "c", "a"} {
		q.page = i + 1
		res := paginate(slices.Clone(hits), q)
		if len(res.Items) != 1 || res.Total != 4 || res.Items[0].NodeID != id {
			t.Fatalf("智能排序第 %d 页 %+v", q.page, res)
		}
	}
}

func TestPinyinConcurrent(t *testing.T) {
	for range 8 {
		t.Run("并发", func(t *testing.T) {
			t.Parallel()
			q := withMode(t, "yinyue", "pinyin")
			if m, ok := q.matchVersion("音乐", "", evidence{}); !ok || m.Mode != "pinyin" {
				t.Errorf("词典并发读取错误 %+v", m)
			}
		})
	}
}

func BenchmarkSearchMegabyte(b *testing.B) {
	for _, text := range []string{"标题\n本文介绍编辑器和文档树操作。", "How to use Markdown for a team wiki.\n"} {
		body := strings.Repeat(text, 1<<20/len(text))
		for _, input := range []string{"zujian", "组件通信"} {
			q, err := parseQuery("q=" + url.QueryEscape(input) + "&scope=body&mode=smart")
			if err != nil {
				b.Fatal(err)
			}
			b.Run(text[:3]+"/"+input, func(b *testing.B) {
				b.ReportAllocs()
				b.SetBytes(int64(len(body)))
				for b.Loop() {
					q.inspect(body, true)
				}
			})
		}
	}
}
