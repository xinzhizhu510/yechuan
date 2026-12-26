// Package airedact 在本地处理 Markdown 中常见的凭据，不需要模型或服务配置。
package airedact

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"
)

const replacement = "*****"

type interval struct{ start, end int }

type scanner struct {
	text   string
	values []interval
	blocks []interval
	broken []interval
}

// Mask 返回脱敏后的正文和替换的值数。遇到残缺私钥会保留原文，外发前必须复核 Sensitive。
func Mask(text string) (string, int) {
	value, n, ok := MaskRange(text, 0, len(text))
	if !ok {
		return text, 0
	}
	return value, n
}

// Sensitive 报告实际需要替换的值或无法安全确定边界的私钥。
func Sensitive(text string) bool {
	s := scan(text)
	return len(s.values) > 0 || len(s.broken) > 0
}

// MaskRange 用完整正文识别凭据，仅返回 UTF-8 字节区间 [start,end) 的处理结果。
// 单独扫描选段会漏掉位于选区前面的字段名，或把截断的私钥当作普通文本。
func MaskRange(body string, start, end int) (value string, count int, ok bool) {
	boundary := func(i int) bool { return i >= 0 && i <= len(body) && (i == len(body) || utf8.RuneStart(body[i])) }
	if start > end || !boundary(start) || !boundary(end) {
		return "", 0, false
	}
	s := scan(body)
	for _, v := range s.broken {
		if v.start < end && start < v.end {
			return "", 0, false
		}
	}
	for _, block := range s.blocks {
		if block.cut(start, end) {
			return "", 0, false
		}
	}
	var out strings.Builder
	cursor := start
	for _, v := range s.values {
		if v.cut(start, end) {
			return "", 0, false
		}
		if v.start < start || v.end > end {
			continue
		}
		out.WriteString(body[cursor:v.start])
		// 每个非空行只留下固定掩码，保留 CRLF、缩进和段落边界。
		for line := range strings.Lines(body[v.start:v.end]) {
			val := strings.TrimSpace(line)
			if val == "" {
				out.WriteString(line)
				continue
			}
			i := strings.Index(line, val)
			out.WriteString(line[:i])
			out.WriteString(replacement)
			out.WriteString(line[i+len(val):])
		}
		cursor = v.end
		count++
	}
	if count == 0 {
		return body[start:end], 0, true
	}
	out.WriteString(body[cursor:end])
	return out.String(), count, true
}

func (v interval) cut(start, end int) bool {
	return v.start < start && start < v.end || v.start < end && end < v.end
}

func (s *scanner) add(start, end int) {
	for line := range strings.Lines(s.text[start:end]) {
		// 独占一行的掩码可能由 Markdown 层加反引号以免渲染成分隔线。
		line = strings.TrimSpace(line)
		if line != "`*****`" && strings.Trim(line, "*") != "" {
			s.values = append(s.values, interval{start, end})
			return
		}
	}
}

func scan(text string) *scanner {
	s := &scanner{text: text}
	s.privateKeys()
	s.assignments()
	s.tables()
	if strings.Contains(text, "://") {
		for _, m := range credentialURL.FindAllStringSubmatchIndex(text, -1) {
			s.add(m[2], m[3])
		}
	}
	for _, m := range token.FindAllStringIndex(text, -1) {
		s.add(m[0], m[1])
	}
	// 同一个值可能同时匹配字段、独立令牌和表格规则，合并交叠区间避免重复计数。
	slices.SortFunc(s.values, func(a, b interval) int { return cmp.Compare(a.start, b.start) })
	merged := s.values[:0]
	for _, v := range s.values {
		if n := len(merged); n > 0 && v.start < merged[n-1].end {
			merged[n-1].end = max(merged[n-1].end, v.end)
		} else {
			merged = append(merged, v)
		}
	}
	s.values = merged
	return s
}
