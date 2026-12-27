package connector

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"yechuan/internal/library"
	"yechuan/internal/search"
)

type documentHit struct {
	NodeID  string          `json:"nodeId"`
	Title   string          `json:"title"`
	Version int             `json:"version"`
	Matches []documentMatch `json:"matches"`
}

type documentMatch struct {
	Source  string `json:"source"`
	Version int    `json:"version"`
	Field   string `json:"field"`
	Mode    string `json:"mode"`
	Title   string `json:"title"`
	Snippet string `json:"snippet,omitempty"`
}

func matchRank(m documentMatch) int {
	rank := slices.Index([]string{"exact", "pinyin", "fuzzy", "similar"}, m.Mode) * 2
	if m.Field == "body" {
		rank++
	}
	return rank
}

func searchDocuments(ctx context.Context, b *library.ExternalBook, in Request, read, similar bool) ([]documentHit, error) {
	query := strings.TrimSpace(in.Query)
	var match func(title, body string) (documentMatch, bool)
	if similar {
		if in.Title != "" {
			query = in.Title
		}
		if strings.TrimSpace(query) == "" || utf8.RuneCountInString(query) > 255 {
			return nil, grantInvalid("请输入 1 到 255 字符的文章标题")
		}
		t, _, err := sanitizeText(query)
		if err != nil {
			return nil, err
		}
		body, _, err := sanitizeText(in.Body)
		if err != nil {
			return nil, err
		}
		match = similarity(t, body)
	} else {
		find, err := search.DocumentMatcher(query)
		if err != nil {
			return nil, err
		}
		match = func(title, body string) (documentMatch, bool) {
			m, ok := find(title, body)
			return documentMatch{Mode: m.Mode, Field: m.Field, Snippet: m.Snippet}, ok
		}
	}
	// 单独授予搜索时只匹配标题，不能根据正文内容试探未授权的词。
	withBody := read && (!similar || in.Body != "")
	hits := map[string][]documentMatch{}
	err := b.Scan(ctx, withBody, func(d library.ExternalSnapshot) {
		title, _, err := sanitizeText(d.Title)
		if err != nil {
			return
		}
		// 相似检测只返回命中标题和依据，正文只作精确比较，不会生成可外发摘要。
		body := d.Body
		if !similar && withBody {
			body, _, err = sanitizeText(d.Body)
			if err != nil {
				body = ""
			}
		}
		m, ok := match(title, body)
		if !ok {
			return
		}
		m.Title, m.Source, m.Version = title, d.Source, d.Version
		hits[d.ID] = append(hits[d.ID], m)
	})
	if err != nil {
		return nil, err
	}
	out := make([]documentHit, 0, len(hits))
	for _, n := range b.Tree() {
		m := hits[n.ID]
		if len(m) == 0 {
			continue
		}
		slices.SortFunc(m, func(a, b documentMatch) int {
			return cmp.Or(cmp.Compare(matchRank(a), matchRank(b)), cmp.Compare(b.Version, a.Version))
		})
		out = append(out, documentHit{n.ID, m[0].Title, n.Version, m})
	}
	slices.SortFunc(out, func(a, b documentHit) int {
		return cmp.Or(cmp.Compare(matchRank(a.Matches[0]), matchRank(b.Matches[0])), strings.Compare(a.Title, b.Title), strings.Compare(a.NodeID, b.NodeID))
	})
	return out[:min(len(out), 20)], nil
}

// 对技术标题保留 C++、C# 等符号，忽略大小写、空白及常用中文标点。
func comparableTitle(title string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || strings.ContainsRune("，。、《》【】「」『』：；（）", r) {
			return -1
		}
		return unicode.ToLower(r)
	}, title)
}

func bigrams(s string) map[[2]rune]bool {
	grams := map[[2]rune]bool{}
	var prev rune
	for i, r := range s {
		if i > 0 {
			grams[[2]rune{prev, r}] = true
		}
		prev = r
	}
	return grams
}

// 找到候选只给出选择，绝不以相似度决定覆盖。短标题只做完整比较。
func similarity(title, body string) func(string, string) (documentMatch, bool) {
	key := comparableTitle(title)
	grams := bigrams(key)
	body = strings.TrimSpace(body)
	return func(candidate, content string) (documentMatch, bool) {
		s := comparableTitle(candidate)
		if key != "" && key == s {
			return documentMatch{Field: "title", Mode: "exact"}, true
		}
		if body != "" && body == strings.TrimSpace(content) {
			return documentMatch{Field: "body", Mode: "exact"}, true
		}
		if len(grams) < 3 {
			return documentMatch{}, false
		}
		other := bigrams(s)
		if len(other) < 3 {
			return documentMatch{}, false
		}
		intersection := 0
		for g := range other {
			if grams[g] {
				intersection++
			}
		}
		if 3*intersection >= len(grams)+len(other) || strings.Contains(key, s) || strings.Contains(s, key) {
			return documentMatch{Field: "title", Mode: "similar"}, true
		}
		return documentMatch{}, false
	}
}
