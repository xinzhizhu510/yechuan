package aimarkdown

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	ext "github.com/yuin/goldmark/extension/ast"
)

const marker = "⟦YC"

var (
	errMarker    = errors.New("保护标记缺失、重复、顺序变化或上下文已改变，请重新生成")
	errSelection = errors.New("请选择完整正文，避免截断代码、表格、链接、图片或 HTML")
)

func token(i int) string { return marker + strconv.Itoa(i+1) + "⟧" }

// Protected 仅在单次请求内持有原文。外部模型只接收 Text()。
type Protected struct {
	source string
	spans  []span
}

func Protect(source string) (*Protected, error) {
	if strings.Contains(source, marker) {
		return nil, errMarker
	}
	_, spans, err := inspect(source)
	if err != nil {
		return nil, err
	}
	return &Protected{source, spans}, nil
}

func (p *Protected) Text() string {
	var b strings.Builder
	cursor := 0
	for i, r := range p.spans {
		b.WriteString(p.source[cursor:r.start])
		b.WriteString(token(i))
		cursor = r.end
	}
	b.WriteString(p.source[cursor:])
	return b.String()
}

// Restore 只允许标记出现一次且次序不变。还原后再解析，避免前缀 !、
// 转义、缩进或外层新链接把同一原文变成别的 Markdown 结构。
func (p *Protected) Restore(candidate string) (string, error) {
	// 先检查带标记的结果。还原内层链接会让外层链接失效，单看最终 AST
	// 会漏掉模型试图额外包裹的地址。
	if err := validateContent(candidate); err != nil {
		return "", err
	}
	var b strings.Builder
	rest := candidate
	for i, r := range p.spans {
		before, after, found := strings.Cut(rest, token(i))
		if !found || strings.Contains(before, marker) {
			return "", errMarker
		}
		b.WriteString(before)
		b.WriteString(p.source[r.start:r.end])
		rest = after
	}
	if strings.Contains(rest, marker) {
		return "", errMarker
	}
	b.WriteString(rest)
	result := b.String()
	q, err := Protect(result)
	if err != nil || !p.sameSpans(q) || q.Text() != candidate {
		return "", errMarker
	}
	return result, nil
}

func (p *Protected) sameSpans(q *Protected) bool {
	if len(p.spans) != len(q.spans) {
		return false
	}
	for i, r := range p.spans {
		v := q.spans[i]
		if v.kind != r.kind || p.source[r.start:r.end] != q.source[v.start:v.end] {
			return false
		}
	}
	return true
}

// Validate 允许新稿中的示例代码。代码之外的站内引用需要由编辑器另行确认。
func Validate(candidate string) error {
	if strings.Contains(candidate, marker) {
		return errMarker
	}
	return validateContent(candidate)
}

func validateContent(candidate string) error {
	return resources(candidate, func(resource) error { return errUnsafe })
}

func boundary(body string, at int) bool {
	return at >= 0 && at <= len(body) && (at == len(body) || utf8.RuneStart(body[at]) &&
		!(at > 0 && body[at-1] == '\r' && body[at] == '\n'))
}

// CheckSelection 使用 UTF-8 字节偏移和左闭右开区间。空区间用于续写光标。
func CheckSelection(body string, start, end int) error {
	return checkRange(body, start, end, false)
}

// CheckLayoutRange 用于已确认需要脱敏的非空选区。即使只有代码或表格，
// 也必须完整覆盖原结构，并且在单独解析时仍能识别该结构。
func CheckLayoutRange(body string, start, end int) error {
	if start == end {
		return errSelection
	}
	return checkRange(body, start, end, true)
}

func checkRange(body string, start, end int, allowProtected bool) error {
	if start > end || !boundary(body, start) || !boundary(body, end) {
		return errSelection
	}
	_, spans, err := inspect(body)
	if err != nil {
		return err
	}
	cursor := start
	hasText := false
	first, count := -1, 0
	for i, r := range spans {
		if start == end && start == r.end {
			// 光标仍在块的最后一行。此时插入文字可能破坏闭合围栏，
			// 或直接改写表格最后一个单元格。
			switch r.kind {
			case ast.KindFencedCodeBlock, ast.KindCodeBlock, ext.KindTable, ast.KindHTMLBlock, ast.KindLinkReferenceDefinition:
				return errSelection
			}
		}
		if r.end <= start || r.start >= end {
			continue
		}
		if start > r.start || end < r.end {
			return errSelection
		}
		if first < 0 {
			first = i
		}
		count++
		hasText = hasText || strings.TrimSpace(body[cursor:r.start]) != ""
		cursor = r.end
	}
	if start != end && !hasText && strings.TrimSpace(body[cursor:end]) == "" && !(allowProtected && count > 0) {
		return errSelection
	}
	// 选区外的引用定义或列表缩进可能影响解析。单独脱敏选区时，
	// 每个受保护节点必须仍在同一相对位置，不能退化成待发送的普通文字。
	if count > 0 && (start > 0 || end < len(body)) {
		_, selected, err := inspect(body[start:end])
		if err != nil || len(selected) != count {
			return errSelection
		}
		for i, r := range selected {
			r.start += start
			r.end += start
			if r != spans[first+i] {
				return errSelection
			}
		}
	}
	return nil
}
