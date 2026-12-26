package search

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type query struct {
	terms                             []term
	bookID, kind, scope, source, mode string
	page, size                        int
}

type term struct {
	text          string
	exclude       bool
	quoted        bool
	pinyin, fuzzy bool
}

// 仅将词首的减号解释为排除操作，保留 C++、foo-bar 和 %_ 等字面符号。
func parseTerms(input string) ([]term, error) {
	var terms []term
	positive := false
	for s := strings.TrimSpace(input); s != ""; s = strings.TrimSpace(s) {
		word := term{}
		if strings.HasPrefix(s, "-") && len(s) > 1 {
			next, _ := utf8.DecodeRuneInString(s[1:])
			if !unicode.IsSpace(next) {
				word.exclude = true
				s = s[1:]
			}
		}
		if strings.HasPrefix(s, `"`) {
			phrase, rest, ok := strings.Cut(s[1:], `"`)
			if !ok || strings.TrimSpace(phrase) == "" {
				return nil, invalid("请检查引号中的搜索短语")
			}
			word.text, s, word.quoted = phrase, rest, true
		} else if end := strings.IndexFunc(s, unicode.IsSpace); end >= 0 {
			word.text, s = s[:end], s[end:]
		} else {
			word.text, s = s, ""
		}
		word.text = strings.ToLower(word.text)
		positive = positive || !word.exclude
		terms = append(terms, word)
	}
	if !positive {
		return nil, invalid("请输入至少一个需要匹配的搜索词")
	}
	return terms, nil
}

// 同一搜索词在不同字段可以按不同方式命中，最终按每个词的最佳匹配合并。
type occurrence struct {
	mode string
	text string
}

type evidence struct {
	found   []occurrence
	snippet string
	line    int
}

// 大小写映射可能改变 UTF-8 字节长度，原文截取不得直接沿用转换后的偏移量。
func highlight(text, lower string, from, to int) string {
	if to <= len(text) && strings.EqualFold(text[from:to], lower[from:to]) {
		return strings.Clone(text[from:to])
	}
	start := utf8.RuneCountInString(lower[:from])
	length := utf8.RuneCountInString(lower[from:to])
	text = dropRunes(text, start)
	return strings.Clone(text[:len(text)-len(dropRunes(text, length))])
}

func dropRunes(text string, n int) string {
	for range n {
		_, size := utf8.DecodeRuneInString(text)
		text = text[size:]
	}
	return text
}

func (q query) inspect(text string, numberLines bool) evidence {
	var result evidence
	if text == "" {
		return result
	}
	lower := strings.ToLower(text)
	first, best := -1, 3
	for i, t := range q.terms {
		pos, end, mode := t.find(lower)
		if mode == "" {
			continue
		}
		if result.found == nil {
			result.found = make([]occurrence, len(q.terms))
		}
		result.found[i].mode = mode
		if t.exclude {
			continue
		}
		result.found[i].text = highlight(text, lower, pos, end)
		if score := modeRank(mode); score < best || score == best && pos < first {
			first, best = pos, score
		}
	}
	if first >= 0 {
		// 大小写转换可能改变 UTF-8 字节长度，按字符在原文截取，防止切坏中文或 emoji。
		index := utf8.RuneCountInString(lower[:first])
		result.snippet = excerpt(text, index)
		if numberLines {
			result.line = 1 + strings.Count(lower[:first], "\n")
		}
	}
	return result
}

func excerpt(text string, index int) string {
	const width = 180
	start := max(0, index-40)
	from, to := 0, len(text)
	n := 0
	for offset := range text {
		if n == start {
			from = offset
		}
		if n == start+width {
			to = offset
			break
		}
		n++
	}
	// 不能让小段结果引用整篇文档的底层字节。
	snippet := strings.Clone(text[from:to])
	if from > 0 {
		snippet = "…" + snippet
	}
	if to < len(text) {
		snippet += "…"
	}
	return snippet
}

// 同一版本内各词可分别命中标题、正文和路径，不允许将两个版本拼成一个命中。
func (q query) matchVersion(title, path string, body evidence) (match, bool) {
	var heading, location evidence
	if q.scope == "all" || q.scope == "quick" || q.scope == "title" {
		heading = q.inspect(title, false)
	}
	if q.scope == "path" || q.scope == "all" || q.scope == "quick" {
		if path != "" && q.scope != "path" {
			path += "/" + title
		}
		location = q.inspect(path, false)
	}
	fields := [...]evidence{heading, body, location}
	result := match{Title: title, Mode: "exact"}
	first := len(fields)
	for i, t := range q.terms {
		best := occurrence{}
		field := len(fields)
		for j, e := range fields {
			if e.found != nil && modeRank(e.found[i].mode) < modeRank(best.mode) {
				best, field = e.found[i], j
			}
		}
		if (best.mode != "") == t.exclude {
			return match{}, false
		}
		if t.exclude {
			continue
		}
		first = min(first, field)
		if !slices.Contains(result.Highlights, best.text) {
			result.Highlights = append(result.Highlights, best.text)
		}
		// 多词搜索按满足所有条件所需的最低匹配精度标记。
		if modeRank(best.mode) > modeRank(result.Mode) {
			result.Mode = best.mode
		}
	}
	result.Field = [...]string{"title", "body", "path"}[first]
	result.Snippet, result.Line = fields[first].snippet, fields[first].line
	return result, true
}
