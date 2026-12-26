package search

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

func modeRank(mode string) int {
	switch mode {
	case "exact":
		return 0
	case "pinyin":
		return 1
	case "fuzzy":
		return 2
	default:
		return 3
	}
}

func latin(r rune) bool { return 'a' <= r && r <= 'z' }

// 引号、负向条件和技术符号保留字面含义。短词不做编辑距离匹配，避免一个字的偏差淹没结果。
func (t *term) configure(mode string) {
	if t.exclude || t.quoted || mode == "exact" {
		return
	}
	n, letters, han := 0, 0, 0
	for _, r := range t.text {
		n++
		switch {
		case latin(r):
			letters++
		case unicode.Is(unicode.Han, r):
			han++
		case '0' <= r && r <= '9':
		default:
			return
		}
	}
	t.pinyin = (mode == "smart" || mode == "pinyin") && n >= 2 && letters > 0
	t.fuzzy = (mode == "smart" || mode == "fuzzy") && (han == n && n >= 3 || letters == n && n >= 4)
}

func (t term) find(text string) (int, int, string) {
	if i := strings.Index(text, t.text); i >= 0 {
		return i, i + len(t.text), "exact"
	}
	if t.pinyin {
		if start, end := pinyinSpan(text, t.text); end > start {
			return start, end, "pinyin"
		}
	}
	if t.fuzzy {
		if start, end := fuzzySpan(text, t.text); end > start {
			return start, end, "fuzzy"
		}
	}
	return 0, 0, ""
}

// 英文按完整单词比较。中文在连续汉字内找片段，不能跨换行或标点补齐拼写。
func fuzzySpan(text, word string) (int, int) {
	english := latin(rune(word[0]))
	// 单次编辑至多移除一个字符。如果中文词的前两个字都不存在，就不必逐位置比较。
	if !english {
		first, n := utf8.DecodeRuneInString(word)
		second, _ := utf8.DecodeRuneInString(word[n:])
		if !strings.ContainsRune(text, first) && !strings.ContainsRune(text, second) {
			return 0, 0
		}
	}
	start := -1
	for i := 0; i <= len(text); {
		r, n := utf8.DecodeRuneInString(text[i:])
		if english && latin(r) || !english && unicode.Is(unicode.Han, r) {
			if start < 0 {
				start = i
			}
		} else if start >= 0 {
			for j := start; j < i; {
				if length := editPrefix(text[j:i], word, english); length > 0 {
					return j, j + length
				}
				if english {
					break
				}
				_, step := utf8.DecodeRuneInString(text[j:i])
				j += step
			}
			start = -1
		}
		if n == 0 {
			break
		}
		i += n
	}
	return 0, 0
}

// 只接受一次编辑。在首个差异处分支一次，然后直接比较剩余后缀，避免为长正文构造距离矩阵。
func editPrefix(value, word string, whole bool) int {
	prefix := 0
	for prefix < len(value) && prefix < len(word) {
		a, size := utf8.DecodeRuneInString(value[prefix:])
		b, _ := utf8.DecodeRuneInString(word[prefix:])
		if a != b {
			break
		}
		prefix += size
	}
	v, w := value[prefix:], word[prefix:]
	matches := func(s, want string) bool {
		if whole {
			return s == want
		}
		return strings.HasPrefix(s, want)
	}
	a, na := utf8.DecodeRuneInString(v)
	b, nb := utf8.DecodeRuneInString(w)
	c, nc := utf8.DecodeRuneInString(v[na:])
	d, nd := utf8.DecodeRuneInString(w[nb:])
	switch {
	case a == d && b == c && matches(v[na+nc:], w[nb+nd:]): // 相邻换位
		return prefix + na + nc + len(w) - nb - nd
	case matches(v[na:], w[nb:]): // 替换
		return prefix + na + len(w) - nb
	case matches(v[na:], w): // 原文多一字
		return prefix + na + len(w)
	case matches(v, w[nb:]): // 输入多一字
		return prefix + len(w) - nb
	}
	return 0
}
