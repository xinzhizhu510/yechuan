package airedact

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

const keyName = `(?i)(?:api[ _-]?key|(?:secret[ _-]?)?access[ _-]?key(?:[ _-]?id)?|client[ _-]?secret|secret(?:[ _-]?(?:id|key))?|private[ _-]?key|authorization|password|passwd|pwd|(?:(?:access|refresh|id|auth|security|session|csrf|bearer)[ _-]?)?token|signature|x-amz-credential|q-ak|ossaccesskeyid|密码|口令|密钥|秘钥|私钥|令牌|访问凭证)`

var (
	// 密钥名允许环境变量前缀和 Markdown 强调，例如 MYSQL_PASSWORD、**API Key**。
	assignment    = regexp.MustCompile(keyName + `["'\x60”’*]{0,3}[ \t]*(?:[:=：]|是|为)[ \t]*|(?:\bbearer|--(?:api-key|password|token))(?:[ \t]+|\r?\n[ \t]*)`)
	scheme        = regexp.MustCompile(`(?i)^(?:bearer|basic|token)(?:[ \t]+|\r?\n[ \t]*)`)
	token         = regexp.MustCompile(`(?i)\b(?:sk-[a-z0-9_-]{6,}|(?:gh[pousr]_|github_pat_|glpat-|xox[baprs]-|AKIA|AKID|ASIA|AIza|LTAI)[a-z0-9_-]{12,}|eyJ[a-z0-9_-]{6,}\.eyJ[a-z0-9_-]{6,}\.[a-z0-9_-]{6,})`)
	credentialURL = regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://[^/\s:@]*:([^/\s@]+)@`)
	placeholder   = regexp.MustCompile(`(?i)^(?:\.{3,}|…+|\*+|redacted|masked|placeholder|undefined|null|false|true|string|bearer|basic|your[-_ ](?:api[-_ ]?key|token|secret|password)|example|示例|说明|描述|值|必填|可选|无|已隐藏|已脱敏|待填写|未设置)$`)
	explanation   = regexp.MustCompile(`^(?:请(?:输入|填写|替换|使用|设置|勿|不要|登录|妥善)|这里填|替换为|用于|建议|不能为空|至少|不可|不能|不要|必须|例如|示例[：:]|示例说明|仅用于|应当|一种|什么|指的|如何)`)
)

func (s *scanner) assignments() {
	covered := 0
	for _, m := range assignment.FindAllStringIndex(s.text, -1) {
		a, b := m[0], m[1]
		if a < covered {
			continue
		}
		// 排除普通单词中的局部匹配，允许 myPassword 等驼峰字段。
		if a > 0 && s.text[a] < 128 && alnum(s.text[a-1]) && !(s.text[a] >= 'A' && s.text[a] <= 'Z') {
			continue
		}
		query := a > 0 && strings.ContainsRune("?&#-", rune(s.text[a-1]))
		start := b
		if strings.HasPrefix(s.text[start:], "\r\n") {
			start++
		}
		if start < len(s.text) && s.text[start] == '\n' {
			start = skipSpace(s.text, start+1)
			if strings.HasPrefix(s.text[start:], "```") || strings.HasPrefix(s.text[start:], "#") || strings.HasPrefix(s.text[start:], "- ") {
				continue
			}
		}
		// **密码：** 后紧跟的空白属于标记而非值。
		if strings.HasPrefix(s.text[start:], "**") && start+2 < len(s.text) && (s.text[start+2] == ' ' || s.text[start+2] == '\t' || strings.HasSuffix(s.text[:a], "**")) {
			start = skipSpace(s.text, start+2)
		}
		if strings.HasPrefix(s.text[a:b], "PWD=") && strings.HasPrefix(s.text[b:], "/") {
			continue
		}
		if block, ok := blockValue(s.text, start); ok {
			if !strings.HasPrefix(strings.TrimSpace(s.text[block.start:block.end]), "-----BEGIN ") {
				s.add(block.start, block.end)
			}
			covered = block.end
			continue
		}
		if !strings.HasPrefix(s.text[start:], "-----BEGIN ") {
			covered = s.value(start, len(s.text), false, query)
		}
	}
}

func alnum(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' }
func skipSpace(text string, start int) int {
	for start < len(text) && (text[start] == ' ' || text[start] == '\t') {
		start++
	}
	return start
}

var quotes = [][2]string{
	{`"`, `"`}, {"'", "'"}, {"\x60", "\x60"}, {"“", "”"}, {"‘", "’"}, {"「", "」"}, {"『", "』"}, {"**", "**"}, {"__", "__"}, {"[", "]"},
}

// 引号中的空格、转义字符、多行口令都属于同一个值。无引号时保留相邻句子和参数。
func (s *scanner) value(start, end int, cell, query bool) int {
	text := s.text[:end]
	if m := scheme.FindStringIndex(text[start:]); m != nil {
		start += m[1]
	}
	quoted := false
	for _, pair := range quotes {
		if !strings.HasPrefix(text[start:], pair[0]) {
			continue
		}
		p := start + len(pair[0])
		if p >= end || pair[0] == "**" && text[p] == '*' {
			break
		}
		close := closing(text, p, pair[0], pair[1])
		if close >= 0 {
			start, end, quoted = p, close, true
		} else if pair[0] != "**" && pair[0] != "__" {
			start = p
		}
		break
	}
	if !quoted && !cell {
		end = start
		for end < len(text) {
			r, n := utf8.DecodeRuneInString(text[end:])
			if strings.ContainsRune(" \t\r\n\x60'\"<>|,;，。；：、！？“”‘’「」『』（）)]}】", r) || (query && (r == '&' || r == '#')) {
				break
			}
			end += n
		}
		for end > start && (text[end-1] == '.' || text[end-1] == '*') {
			end--
		}
	}
	if start >= end {
		return start
	}
	v := text[start:end]
	if m := scheme.FindStringIndex(v); m != nil {
		start += m[1]
		v = v[m[1]:]
	}
	if strings.TrimSpace(v) == "" || placeholder.MatchString(v) || strings.HasPrefix(v, "${") || strings.HasPrefix(v, "{{") || strings.HasPrefix(v, "[REDACTED") ||
		strings.HasPrefix(v, "<") || strings.HasPrefix(v, "process.env.") || strings.HasPrefix(v, "os.Getenv(") || strings.HasPrefix(v, "$ENV") ||
		(!quoted && explanation.MatchString(v)) {
		return end
	}
	s.add(start, end)
	return end
}

func closing(text string, start int, open, delim string) int {
	for i := start; i < len(text); i++ {
		// 中文引号的开、闭符号不同，不跨行找闭符，防止重复的未闭合值扫描整篇。
		if text[i] == '\n' && delim != "\"" && delim != "'" {
			return -1
		}
		if open != delim && strings.HasPrefix(text[i:], open) {
			return -1
		}
		if text[i] == '\\' {
			i++
			continue
		}
		if strings.HasPrefix(text[i:], delim) {
			return i
		}
	}
	return -1
}
