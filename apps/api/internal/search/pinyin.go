package search

import (
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/mozillazg/go-pinyin"
)

// 缓存上限为静态字典中的汉字数。文集正文、查询、匹配结果均不进入进程级缓存。
var syllables sync.Map

func readings(r rune) []string {
	if cached, ok := syllables.Load(r); ok {
		return cached.([]string)
	}
	if _, ok := pinyin.PinyinDict[int(r)]; !ok {
		return nil
	}
	var out []string
	for _, s := range pinyin.SinglePinyin(r, pinyin.Args{Style: pinyin.Normal, Heteronym: true}) {
		if s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	syllables.Store(r, out)
	return out
}

// 按原文字符边界匹配，不把长正文展开成拼音字符串。每个查询偏移只保留一个候选，
// 多音字的读音可并行推进，不因连续多音字枚举所有组合。首字母与全拼分别匹配。
func pinyinSpan(text, word string) (int, int) {
	// 纯英文正文和代码无需维护候选，也不应把单词间的空格当成可忽略的拼音分界。
	if strings.IndexFunc(text, func(r rune) bool { return r > unicode.MaxASCII && unicode.Is(unicode.Han, r) }) < 0 {
		return 0, 0
	}
	type state struct {
		start, offset, gaps int
		initials, converted bool
	}
	active := make([]state, 0, 2*len(word)+2)
	next := make([]state, 0, cap(active))
	seen := make([]int, 2*len(word))
	gaps := 0
	for i, r := range text {
		if (r == ' ' || r == '\t') && len(active) > 0 {
			gaps++
			continue
		}
		size := utf8.RuneLen(r)
		var options []string
		if unicode.Is(unicode.Han, r) {
			options = readings(r)
		}
		if len(options) == 0 && !latin(r) && !(r >= '0' && r <= '9') {
			active = active[:0]
			continue
		}
		active = append(active, state{start: i, gaps: gaps}, state{start: i, gaps: gaps, initials: true})
		for _, s := range active {
			// 只忽略少量排版空格，避免跨段拼接或返回超长高亮。
			if gaps-s.gaps > 8 {
				continue
			}
			remaining := word[s.offset:]
			advance := func(n int, converted bool) bool {
				to := s.offset + n
				if to == len(word) {
					return s.converted || converted
				}
				key := to
				if s.initials {
					key += len(word)
				}
				if seen[key] != i+1 {
					seen[key] = i + 1
					next = append(next, state{s.start, to, s.gaps, s.initials, s.converted || converted})
				}
				return false
			}
			if strings.HasPrefix(remaining, text[i:i+size]) && advance(size, false) {
				return s.start, i + size
			}
			for _, opt := range options {
				if s.initials {
					opt = opt[:1]
				}
				if strings.HasPrefix(remaining, opt) && advance(len(opt), true) {
					return s.start, i + size
				}
			}
		}
		active, next = next, active[:0]
	}
	return 0, 0
}
