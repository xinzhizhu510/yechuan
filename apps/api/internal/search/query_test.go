package search

import (
	"net/url"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestParseQuery(t *testing.T) {
	raw := url.QueryEscape(`  C++ "Bird Watch" 边界 foo-bar 50%_A -"秋季 观察" -临时  `)
	q, err := parseQuery("q=" + raw)
	want := []term{{text: "c++"}, {text: "bird watch", quoted: true}, {text: "边界"}, {text: "foo-bar"}, {text: "50%_a"}, {text: "秋季 观察", quoted: true, exclude: true}, {text: "临时", exclude: true}}
	if err != nil || !slices.Equal(q.terms, want) || q.page != 1 || q.size != 20 || q.kind != "all" || q.source != "all" || q.scope != "all" || q.mode != "exact" {
		t.Fatalf("query=%+v err=%v", q, err)
	}
	bookID := strings.Repeat("a", 32)
	q, err = parseQuery("q=" + strings.Repeat("川", 128) + "&page=2147483647&pageSize=50&kind=doc&source=draft&scope=quick&bookId=" + bookID)
	if err != nil || q.page != 2147483647 || q.size != 50 || q.kind != "doc" || q.source != "draft" || q.scope != "quick" || q.bookID != bookID {
		t.Fatalf("query=%+v err=%v", q, err)
	}
	for _, raw := range []string{"", "q=", "q=++", "q=" + strings.Repeat("川", 129), "q=%XX", "q=%ff", "q=%00", "q=x&q=y", "q=%22%22", "q=%22未闭合", "q=-仅排除", "q=x&page=0", "q=x&page=-1", "q=x&page=2147483648", "q=x&pageSize=51", "q=x&pageSize=0", "q=x&kind=image", "q=x&scope=hidden", "q=x&source=history", "q=x&bookId=1", "q=x&bookId=", "q=x&pageSize=1&pageSize=2", "q=x&unknown=y"} {
		if _, err := parseQuery(raw); err == nil {
			t.Errorf("未拒绝无效搜索参数 %q", raw)
		}
	}
}

func mustQuery(t *testing.T, input, scope string) query {
	t.Helper()
	q, err := parseQuery("scope=" + scope + "&q=" + url.QueryEscape(input))
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func TestSearchScopes(t *testing.T) {
	for _, tc := range []struct {
		scope, input, field string
		line                int
	}{
		{"all", "COre", "title", 0},
		{"all", `core "bird watch"`, "title", 0},
		{"all", "core -Bird", "", 0},
		{"body", `"bird watch" -冬季`, "body", 3},
		{"body", "50%_a c++", "body", 2},
		{"body", "50Xa", "", 0},
		{"title", "bird", "", 0},
		{"title", "core -bird", "title", 0},
		{"path", "页川/目录", "path", 0},
		{"path", "core", "", 0},
		{"quick", "目录/core", "path", 0},
		{"quick", "bird", "", 0},
		{"quick", "core -目录", "", 0},
	} {
		q := mustQuery(t, tc.input, tc.scope)
		var body evidence
		if tc.scope == "body" || tc.scope == "all" {
			body = q.inspect("# 标题\nC++ 50%_A\nBird Watch", true)
		}
		m, ok := q.matchVersion("Core 编程", "页川/目录", body)
		if ok != (tc.field != "") || m.Field != tc.field || m.Line != tc.line {
			t.Errorf("%+v 得到 %+v, %v", tc, m, ok)
		}
	}
}

func TestUnicodeSnippetAndLine(t *testing.T) {
	q := mustQuery(t, "查找", "body")
	original := strings.Repeat("页川🌊", 100) + "\r\n\r\n" + strings.Repeat("K", 45) + "查找" + strings.Repeat("结束页", 100)
	m, ok := q.matchVersion("", "", q.inspect(original, true))
	if !ok || m.Line != 3 || !utf8.ValidString(m.Snippet) || !strings.Contains(m.Snippet, "K查找结束页") || utf8.RuneCountInString(m.Snippet) > 182 || !strings.HasPrefix(m.Snippet, "…") || !strings.HasSuffix(m.Snippet, "…") {
		t.Fatalf("摘要和命中行不正确 %+v", m)
	}
}
