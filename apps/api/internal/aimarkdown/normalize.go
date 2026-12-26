package aimarkdown

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
)

var (
	looseHeading = regexp.MustCompile(`^(#{1,6})([\p{L}].*)$`)
	sectionTitle = regexp.MustCompile(`^([一二三四五六七八九十]{1,3}、|第[一二三四五六七八九十0-9]{1,3}(章|节|部分))\s*\S`)
	listPrefix   = regexp.MustCompile(`^([1-9][0-9]{0,2}[、.．)）]|\([1-9][0-9]{0,2}\)|（[1-9][0-9]{0,2}）|[•●▪◦·-])[ \t　]*`)
	transition   = regexp.MustCompile(`^(接下来|下一步|另外|此外|与此同时|另一方面|但[是，]|然而|因此|最后|需要注意|总之)`)
)

// 跨行的强调不能在中间加空行。检查实际行内结构，避免因为变量名含
// 下划线、配置行中有等号或已脱敏的 ***** 就锁住整个段落。
func crossesLines(n ast.Node, s string) bool {
	if !strings.Contains(s, "\n") {
		return false
	}
	if strings.Contains(s, "\\\n") || strings.Contains(s, "\\\r\n") {
		return true
	}
	for _, line := range strings.Split(s, "\n") {
		if strings.Count(line, "==")%2 != 0 {
			return true
		}
	}
	for child := n.FirstChild(); child != nil; child = child.NextSibling() {
		if !child.HasChildren() {
			continue
		}
		cross := false
		_ = ast.Walk(child, func(node ast.Node, enter bool) (ast.WalkStatus, error) {
			if t, ok := node.(*ast.Text); ok && enter && (t.SoftLineBreak() || t.HardLineBreak()) {
				cross = true
				return ast.WalkStop, nil
			}
			return ast.WalkContinue, nil
		})
		if cross {
			return true
		}
	}
	return false
}

func isHan(r rune) bool { return unicode.Is(unicode.Han, r) }

// #123、#fff、#tag 和 #!/bin/sh 不能当成文章标题。
func fixHeading(line string) string {
	match := looseHeading.FindStringSubmatch(line)
	if match == nil || (match[1] == "#" && !strings.ContainsFunc(match[2], isHan)) {
		return ""
	}
	return match[1] + " " + match[2]
}

func shortTitle(line string) bool {
	return utf8.RuneCountInString(line) <= 28 && !strings.ContainsAny(line, "。？！；，,.?!;=|#*⟦")
}

// 只采信连续、同类型的列表标记。保留显式起始数字，避免将版本号、
// 负数、年份和不连续编号改成自动编号的 Markdown 列表。
type pastedItem struct {
	series string
	number int
	value  string
}

func listItem(line string) pastedItem {
	prefix := listPrefix.FindString(line)
	if prefix == "" || len(prefix) == len(line) {
		return pastedItem{}
	}
	value := line[len(prefix):]
	first, _ := utf8.DecodeRuneInString(value)
	if unicode.IsDigit(first) || blockStart.MatchString(value) || strings.TrimSpace(value) == "*****" {
		return pastedItem{}
	}
	label := strings.TrimSpace(prefix)
	if label == "-" && !isHan(first) {
		return pastedItem{}
	} // 命令行参数也常以 - 开头。
	digits := strings.Trim(label, "（(）).．、")
	number, _ := strconv.Atoi(digits)
	series := label
	if number > 0 {
		series = strings.Replace(label, digits, "", 1)
	}
	return pastedItem{series, number, value}
}

func hints(lines []string) []string {
	out := make([]string, len(lines))
	for i := 0; i < len(lines); {
		item := listItem(lines[i])
		j := i + 1
		sequential := true
		if item.series != "" {
			for ; j < len(lines); j++ {
				next := listItem(lines[j])
				if item.series != next.series {
					break
				}
				if item.number != 0 && next.number != item.number+j-i {
					sequential = false
				}
			}
		}
		if sequential && j-i >= 2 {
			style := "bullet"
			if item.number > 0 {
				style = "ordered"
			}
			for k := i; k < j; k++ {
				out[k] = style
			}
			if i > 0 && out[i-1] == "" && shortTitle(lines[i-1]) && listItem(lines[i-1]).series == "" {
				out[i-1] = "h2"
			}
		} else if j < len(lines) && shortTitle(lines[i]) && sectionTitle.MatchString(lines[i]) && !sectionTitle.MatchString(lines[j]) {
			out[i] = "h2"
		}
		i = j
	}
	return out
}

// 优先在转折、递进和总结句前断开，避免段尾仅剩一两句很短的文字。
func splitLongLine(parts []part, line string) {
	if len(parts) < 2 {
		return
	}
	target, tail := 160, 80
	if strings.ContainsFunc(line, isHan) {
		target, tail = 64, 32
	}
	remaining := utf8.RuneCountInString(line)
	if remaining < target+tail {
		return
	}
	written := 0
	for i := 1; i < len(parts); i++ {
		count := utf8.RuneCountInString(parts[i-1].text)
		remaining -= count
		written += count
		if remaining < tail {
			break
		}
		next := utf8.RuneCountInString(parts[i].text)
		if written >= target || (written >= target*2/3 && (remaining-next < tail || transition.MatchString(parts[i].text))) {
			parts[i].hint = "break"
			written = 0
		}
	}
}
