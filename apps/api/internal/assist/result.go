package assist

import (
	"encoding/json"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"yechuan/internal/aimarkdown"
	"yechuan/internal/core"
)

func unsafeResult() error {
	return core.Error(422, "ai_invalid_output", "建议格式不符或破坏了原文结构，未生成可采纳结果")
}

func structured(text string, out any) bool {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.DisallowUnknownFields()
	return dec.Decode(out) == nil && dec.Decode(new(any)) == io.EOF
}

func suitable(text string) bool {
	return strings.TrimSpace(text) != "" && len(text) <= 1<<20 && aimarkdown.Validate(text) == nil
}

func validTitle(text string) bool {
	return suitable(text) && utf8.RuneCountInString(text) <= 255 && strings.IndexFunc(text, unicode.IsControl) < 0 && strings.TrimSpace(text) == text
}

func (w *work) proposal(raw string) (proposal, error) {
	var c candidate
	var err error
	source := w.doc.Body[w.start:w.end]
	if !w.preview.Local && (len(raw) > 1<<20 || strings.TrimSpace(raw) == "" || !utf8.ValidString(raw) || strings.ContainsRune(raw, 0)) {
		return proposal{}, unsafeResult()
	}
	switch w.in.Action {
	case "format", "normalize":
		c.Body, err = w.layoutCandidate(raw)
	case "rewrite":
		c.Body, err = w.protected.Restore(raw)
	case "generate":
		if !structured(raw, &c) || !validTitle(c.Title) || !suitable(c.Summary) || !suitable(c.Body) || c.Titles != nil {
			return proposal{}, unsafeResult()
		}
	case "titles":
		if !structured(raw, &c) || len(c.Titles) != 3 || c.Body != "" || c.Summary != "" || c.Title != "" {
			return proposal{}, unsafeResult()
		}
		seen := map[string]bool{}
		for _, s := range c.Titles {
			if !validTitle(s) || seen[s] {
				return proposal{}, unsafeResult()
			}
			seen[s] = true
		}
	default:
		if !suitable(raw) {
			return proposal{}, unsafeResult()
		}
		if w.in.Action == "summary" {
			c.Summary = raw
		} else {
			c.Body = raw
		}
	}
	if err != nil || len(c.Body) > 1<<20 {
		return proposal{}, unsafeResult()
	}
	p := proposal{Candidate: c, RedactionCount: w.preview.RedactionCount}
	switch w.in.Action {
	case "format", "normalize", "rewrite":
		if strings.TrimSpace(c.Body) == "" || aimarkdown.CheckMerge(w.mergeBase(), w.doc.Body[:w.start]+c.Body+w.doc.Body[w.end:], false) != nil {
			return proposal{}, unsafeResult()
		}
		if w.in.Action == "rewrite" {
			p.Changes = changes(source, c.Body)
		}
	}
	p.Ticket, p.Expires = w.issue("apply", c)
	return p, nil
}

// 只在普通段落可逐一对应时允许分段采纳。相同开头、结构化块、合并拆分都退回整体确认。
func changes(before, after string) []change {
	if strings.ContainsAny(before+after, "\r[]`<>|") {
		return nil
	}
	a, b := strings.Split(before, "\n\n"), strings.Split(after, "\n\n")
	if len(a) != len(b) || len(a) < 2 || len(a) > 200 {
		return nil
	}
	seen := map[string]bool{}
	var items []change
	for i, s := range a {
		if strings.ContainsAny(s+b[i], "\n") || strings.TrimSpace(s) == "" || strings.TrimSpace(b[i]) == "" {
			return nil
		}
		r := []rune(s)
		key := string(r[:min(2, len(r))])
		if seen[key] || !strings.HasPrefix(b[i], key) || !unicode.IsLetter(r[0]) {
			return nil
		}
		seen[key] = true
		if s != b[i] {
			items = append(items, change{i, s, b[i]})
		}
	}
	return items
}

func selectedText(before, after string, selected []int) (string, error) {
	if selected == nil {
		return after, nil
	}
	if len(selected) == 0 {
		return "", invalid("请至少选择一处修改")
	}
	items := changes(before, after)
	byIndex := make(map[int]string, len(items))
	for _, item := range items {
		byIndex[item.Index] = item.After
	}
	parts := strings.Split(before, "\n\n")
	for _, i := range selected {
		value, ok := byIndex[i]
		if !ok {
			return "", invalid("所选段落无法独立采纳")
		}
		parts[i] = value
		delete(byIndex, i)
	}
	return strings.Join(parts, "\n\n"), nil
}

func join(a, b string) string {
	if a == "" || b == "" {
		return a + b
	}
	return strings.TrimRight(a, "\r\n") + "\n\n" + strings.TrimLeft(b, "\r\n")
}

func (w *work) merge(in adoption) (draft, error) {
	d := draft{ID: w.node, UndoVersion: w.in.Version, Title: w.doc.Title, Body: w.doc.Body}
	c := in.Candidate
	b := d.Body
	modeErr := invalid("请选择当前建议支持的采纳位置和内容")
	if in.Overwrite && in.Mode != "replaceAll" || in.UseSummary && w.in.Action != "generate" || in.UseTitle && w.in.Action != "generate" || in.TitleIndex != nil && w.in.Action != "titles" || in.Selected != nil && w.in.Action != "rewrite" {
		return d, modeErr
	}
	strict := false
	switch w.in.Action {
	case "titles":
		if in.Mode != "title" || in.TitleIndex == nil || *in.TitleIndex < 0 || *in.TitleIndex >= len(c.Titles) {
			return d, modeErr
		}
		d.Title = c.Titles[*in.TitleIndex]
	case "summary":
		if in.Mode != "prepend" {
			return d, modeErr
		}
		d.Body = join(c.Summary, b)
	case "continue":
		if in.Mode != "insert" {
			return d, modeErr
		}
		d.Body = b[:w.cursor] + c.Body + b[w.cursor:]
	case "format", "normalize", "rewrite":
		text, err := selectedText(b[w.start:w.end], c.Body, in.Selected)
		if err != nil {
			return d, err
		}
		strict = true
		switch {
		case in.Mode == "replace":
			d.Body = b[:w.start] + text + b[w.end:]
		case w.in.Action == "rewrite" && in.Mode == "after" && in.Selected == nil:
			d.Body = join(b[:w.end], text) + b[w.end:]
		default:
			return d, modeErr
		}
	case "generate", "outline":
		text := c.Body
		if in.UseSummary {
			text = join(c.Summary, text)
		}
		if in.UseTitle {
			d.Title = c.Title
		}
		switch in.Mode {
		case "title":
			if c.Title == "" || in.UseSummary {
				return d, modeErr
			}
			d.Title = c.Title
		case "prepend":
			if c.Summary == "" || in.UseTitle {
				return d, modeErr
			}
			d.Body = join(c.Summary, b)
		case "append":
			d.Body = join(b, text)
		case "insert":
			if w.in.Cursor == nil {
				return d, modeErr
			}
			d.Body = b[:w.cursor] + text + b[w.cursor:]
		case "replaceAll":
			if b != "" && !in.Overwrite {
				return d, invalid("覆盖已有正文需再次确认")
			}
			d.Body = text
		default:
			return d, modeErr
		}
	default:
		return d, modeErr
	}
	if len(d.Body) > 1<<20 {
		return d, core.Error(413, "ai_body_limit", "采纳后的正文超过 1 MiB")
	}
	if b == d.Body && d.Title == w.doc.Title {
		return d, core.Error(409, "ai_unchanged", "文档内容没有变化")
	}
	// 覆盖全文需要独立确认，新稿已在签发前逐字段校验。
	if b != d.Body {
		if in.Mode == "replaceAll" {
			if aimarkdown.Validate(d.Body) != nil {
				return d, unsafeResult()
			}
		} else if aimarkdown.CheckMerge(w.mergeBase(), d.Body, !strict) != nil {
			return d, unsafeResult()
		}
	}
	return d, nil
}
