package airedact

import (
	"regexp"
	"strings"
)

var (
	pemMarker = regexp.MustCompile(`-----(BEGIN|END) ((?:[A-Z0-9]+ )*PRIVATE KEY(?: BLOCK)?)-----`)
	cellKey   = regexp.MustCompile(`^` + keyName + `$`)
	divider   = regexp.MustCompile(`^[ \t]*\|?[ \t]*:?-+:?[ \t]*(?:\|[ \t]*:?-+:?[ \t]*)+\|?[ \t]*\r?$`)
)

func (s *scanner) privateKeys() {
	// 仅替换成对出现、同类型且未跨越代码围栏的私钥。缺少边界时拒绝处理，
	// 防止意外覆盖正文或将残余载荷当成普通文本发送。
	var kind string
	head, payload := 0, 0
	for _, m := range pemMarker.FindAllStringSubmatchIndex(s.text, -1) {
		name := s.text[m[4]:m[5]]
		if s.text[m[2]:m[3]] == "BEGIN" {
			if kind != "" {
				s.broken = append(s.broken, interval{head, m[0]})
			}
			head, payload, kind = m[0], m[1], name
			continue
		}
		block := interval{head, m[1]}
		if kind != name || strings.Contains(s.text[payload:m[0]], "```") || strings.Contains(s.text[payload:m[0]], "~~~") {
			s.broken = append(s.broken, block)
		} else {
			s.blocks = append(s.blocks, block)
			s.add(payload, m[0])
		}
		head, kind = m[1], ""
	}
	if kind != "" {
		s.broken = append(s.broken, interval{head, len(s.text)})
	}
}

// YAML 的 | 和 > 后只读取后续缩进行。保留块标记与下一项配置。
func blockValue(text string, start int) (interval, bool) {
	if start == len(text) || !strings.ContainsRune("|>", rune(text[start])) {
		return interval{}, false
	}
	pos := start
	if text[pos] == '|' || text[pos] == '>' {
		pos++
		if pos < len(text) && (text[pos] == '+' || text[pos] == '-') {
			pos++
		}
		pos = skipSpace(text, pos)
	}
	if pos < len(text) && text[pos] == '\r' {
		pos++
	}
	if pos >= len(text) || text[pos] != '\n' {
		return interval{}, false
	}
	pos++
	indent := skipSpace(text, pos) - pos
	if indent == 0 {
		return interval{}, false
	}
	v := interval{pos, pos}
	for line := range strings.Lines(text[pos:]) {
		if strings.TrimSpace(line) != "" && skipSpace(line, 0) < indent {
			break
		}
		v.end += len(line)
	}
	v.end -= len(text[v.start:v.end]) - len(strings.TrimRight(text[v.start:v.end], "\r\n"))
	return v, v.start < v.end
}

func cells(line string, offset int) []interval {
	left := strings.TrimLeft(line, " \t")
	pos := len(line) - len(left)
	end := len(strings.TrimRight(line, " \t\r"))
	if pos < end && line[pos] == '|' {
		pos++
	}
	var row []interval
	for i := pos; i <= end; i++ {
		if i != end && (line[i] != '|' || i > 0 && line[i-1] == '\\') {
			continue
		}
		if i == end && pos == i {
			break
		}
		a, b := skipSpace(line[:i], pos), i
		for b > a && (line[b-1] == ' ' || line[b-1] == '\t') {
			b--
		}
		row = append(row, interval{offset + a, offset + b})
		pos = i + 1
	}
	return row
}

// 同时支持“字段 | 值”键值行和列名为“密码”等字段的整列。
func (s *scanner) tables() {
	if !strings.Contains(s.text, "|") {
		return
	}
	var columns []bool
	offset := 0
	for offset < len(s.text) {
		line, rest, _ := strings.Cut(s.text[offset:], "\n")
		base := offset
		offset += len(line) + 1
		if !strings.Contains(line, "|") {
			columns = nil
			continue
		}
		if divider.MatchString(line) {
			continue
		}
		row := cells(line, base)
		next, _, _ := strings.Cut(rest, "\n")
		header := divider.MatchString(next)
		if header {
			columns = make([]bool, len(row))
		}
		prevKey := false
		for i, v := range row {
			name := strings.Trim(s.text[v.start:v.end], "*\x60'\"_ ")
			isKey := cellKey.MatchString(name)
			if header {
				columns[i] = isKey
			} else if prevKey || i < len(columns) && columns[i] {
				if !isKey || !prevKey {
					s.value(v.start, v.end, true, false)
				}
			}
			prevKey = isKey
		}
	}
}
