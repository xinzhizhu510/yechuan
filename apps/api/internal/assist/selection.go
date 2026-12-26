package assist

import (
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"yechuan/internal/aimarkdown"
	"yechuan/internal/core"
)

func invalid(msg string) error { return core.Error(400, "invalid_ai_input", msg) }
func invalidRange() error {
	return core.Error(400, "ai_range", "请重新选择完整的文字范围，避免截断代码、表格、链接或图片")
}

// 与编辑器统一使用 UTF-16 偏移。保留 CRLF，拒绝代理对中间的位置。
func offset(body string, pos int) (int, error) {
	for i, r := range body {
		if pos == 0 {
			return i, nil
		}
		pos -= utf16.RuneLen(r)
		if pos < 0 {
			break
		}
	}
	if pos == 0 {
		return len(body), nil
	}
	return 0, invalidRange()
}

func units(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

func bounds(body string, r *span) (int, int, error) {
	start, end := 0, len(body)
	if r != nil {
		if r.Start >= r.End {
			return 0, 0, invalidRange()
		}
		var err error
		start, err = offset(body, r.Start)
		if err != nil {
			return 0, 0, err
		}
		end, err = offset(body, r.End)
		if err != nil {
			return 0, 0, err
		}
	}
	if start >= end {
		return 0, 0, invalidRange()
	}
	return start, end, nil
}

func region(body string, r *span) (int, int, error) {
	start, end, err := bounds(body, r)
	if err != nil || aimarkdown.CheckSelection(body, start, end) != nil {
		return 0, 0, invalidRange()
	}
	return start, end, nil
}

var heading = regexp.MustCompile(`(?m)^ {0,3}#{1,6}[ \t]+`)

func continuation(body string, pos int) (int, int, error) {
	end, err := offset(body, pos)
	if err != nil || aimarkdown.CheckSelection(body, end, end) != nil {
		return 0, 0, invalidRange()
	}
	start := end
	for i := 0; i < 1500 && start > 0; i++ {
		_, size := utf8.DecodeLastRuneInString(body[:start])
		start -= size
	}
	if start > 0 && start < end && body[start] == '\n' && body[start-1] == '\r' {
		start++
	}
	lines := heading.FindAllStringIndex(body[start:end], -1)
	if len(lines) > 0 {
		start += lines[len(lines)-1][0]
	}
	if strings.TrimSpace(body[start:end]) == "" {
		return end, end, nil
	}
	if aimarkdown.CheckSelection(body, start, end) != nil {
		return 0, 0, invalidRange()
	}
	return start, end, nil
}

func (w *work) selectText() error {
	in, b := w.in, w.doc.Body
	if in.Cursor != nil {
		pos, err := offset(b, *in.Cursor)
		if err != nil || aimarkdown.CheckSelection(b, pos, pos) != nil {
			return invalidRange()
		}
		w.cursor = pos
	}
	var err error
	selectRegion := region
	if in.isLayout() {
		// 排版另行核对完整的 Markdown 和密钥边界，支持纯代码块的本地脱敏。
		selectRegion = bounds
	}
	switch in.Scope {
	case "", "none":
		if in.Range != nil {
			return invalidRange()
		}
		if in.Action == "continue" && in.Scope == "" {
			w.start, w.end, err = continuation(b, *in.Cursor)
		}
	case "document":
		if in.Range != nil || in.Action == "continue" {
			return invalidRange()
		}
		w.start, w.end, err = selectRegion(b, nil)
	case "selection", "section":
		if in.Range == nil {
			return invalidRange()
		}
		w.start, w.end, err = selectRegion(b, in.Range)
		if in.Action == "continue" && (w.end > w.cursor || utf8.RuneCountInString(b[w.start:w.end]) > 1500) {
			return invalidRange()
		}
	default:
		return invalidRange()
	}
	if err != nil {
		return err
	}
	if w.start != w.end {
		w.preview.Range = &span{units(b[:w.start]), units(b[:w.end])}
	}
	switch in.Action {
	case "format", "normalize":
		if w.start == w.end || w.start > 0 && b[w.start-1] != '\n' || w.end < len(b) && b[w.end] != '\n' && b[w.end] != '\r' && b[w.end-1] != '\n' {
			return invalid("排版请选择完整行、小节或全文")
		}
	case "continue":
		if w.start == w.end && strings.TrimSpace(in.Instruction) == "" {
			return invalid("请添加续写要求或选择上文")
		}
	case "rewrite", "summary", "titles":
		if w.start == w.end {
			return invalid("请明确选择选区、小节或全文")
		}
	}
	return nil
}
