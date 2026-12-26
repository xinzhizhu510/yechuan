// Package aimarkdown 负责写作素材的 Markdown 保护，以及仅由服务端执行的排版。
package aimarkdown

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	ext "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

var (
	errStructure = errors.New("无法安全识别 Markdown 结构，请检查选区和标记")
	errUnsafe    = errors.New("候选包含新增链接、图片或 HTML，请移除后重试")
	// 纯文本中的地址不一定是 Markdown 链接，仍需避免发送私密路径。
	address  = regexp.MustCompile("(?i)(?:https?://|ftp://|www\\.|mailto:|/api/(?:books|shares)/)[^\\s<>\"'`\\[\\]，。！？；、（）]+")
	markdown = newParser()
)

// Goldmark 只持久化行内节点的起始位置。复用解析过程记录末尾，
// 避免用正则猜测嵌套括号、引用链接、转义和不同长度的反引号。
type positioned struct{ parser.InlineParser }

func (p positioned) Parse(parent ast.Node, r text.Reader, pc parser.Context) ast.Node {
	n := p.InlineParser.Parse(parent, r, pc)
	switch n.(type) {
	case *ast.Link, *ast.Image, *ast.AutoLink, *ast.RawHTML, *ast.CodeSpan:
		_, pos := r.Position()
		n.SetAttributeString("end", pos.Start)
	}
	return n
}

func (p positioned) CloseBlock(parent ast.Node, r text.Reader, pc parser.Context) {
	if c, ok := p.InlineParser.(parser.CloseBlocker); ok {
		c.CloseBlock(parent, r, pc)
	}
}

func newParser() parser.Parser {
	inlines := parser.DefaultInlineParsers()
	for i := range inlines {
		inlines[i].Value = positioned{inlines[i].Value.(parser.InlineParser)}
	}
	p := parser.NewParser(parser.WithBlockParsers(parser.DefaultBlockParsers()...),
		parser.WithInlineParsers(inlines...),
		parser.WithParagraphTransformers(parser.DefaultParagraphTransformers()...))
	return goldmark.New(goldmark.WithParser(p),
		goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.TaskList)).Parser()
}

type span struct {
	start, end int
	kind       ast.NodeKind
}

func lineStart(s string, i int) int {
	return strings.LastIndexByte(s[:i], '\n') + 1
}

func lineEnd(s string, i int) int {
	if j := strings.IndexByte(s[i:], '\n'); j >= 0 {
		i += j
		if i > 0 && s[i-1] == '\r' {
			i--
		}
		return i
	}
	return len(s)
}

func nextLine(s string, i int) int {
	if j := strings.IndexByte(s[i:], '\n'); j >= 0 {
		return i + j + 1
	}
	return len(s)
}

// 围栏自身不在 Lines 中。闭合行紧跟代码末行，空块则紧跟起始行。
func fenceEnd(s string, n *ast.FencedCodeBlock) int {
	at := nextLine(s, n.Pos())
	if lines := n.Lines(); lines.Len() > 0 {
		at = lines.At(lines.Len() - 1).Stop
	}
	if at >= len(s) {
		return len(s)
	}
	end := lineEnd(s, at)
	if strings.Contains(s[at:end], "```") || strings.Contains(s[at:end], "~~~") {
		return end
	}
	// 引用或列表里的未闭合围栏可能由容器结束。保留容器外的正文。
	return len(strings.TrimRight(s[:at], "\r\n"))
}

func nodeSpan(s string, n ast.Node) (span, error) {
	start := n.Pos()
	if start < 0 || start >= len(s) {
		return span{}, errStructure
	}
	end := 0
	if n.Type() == ast.TypeInline {
		v, _ := n.AttributeString("end")
		end, _ = v.(int)
	} else {
		start = lineStart(s, start)
		switch b := n.(type) {
		case *ast.FencedCodeBlock:
			end = fenceEnd(s, b)
		case *ext.Table:
			// 没有数据行的表格仍须覆盖对齐分隔行。
			i := nextLine(s, start)
			if row, ok := b.LastChild().(*ext.TableRow); ok {
				i = row.Pos()
			}
			end = lineEnd(s, i)
		default:
			lines := n.Lines()
			if lines.Len() == 0 {
				return span{}, errStructure
			}
			i := lines.At(lines.Len() - 1).Start
			if b, ok := n.(*ast.HTMLBlock); ok && b.HasClosure() {
				i = b.ClosureLine.Start
			}
			end = lineEnd(s, i)
		}
	}
	if end <= start || end > len(s) {
		return span{}, errStructure
	}
	return span{start, end, n.Kind()}, nil
}

func inspect(s string) (ast.Node, []span, error) {
	if !utf8.ValidString(s) || strings.IndexByte(s, 0) >= 0 {
		return nil, nil, errStructure
	}
	root := markdown.Parse(text.NewReader([]byte(s)))
	var spans []span
	err := ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n.(type) {
		case *ast.Link, *ast.Image, *ast.AutoLink, *ast.CodeSpan, *ast.RawHTML,
			*ast.CodeBlock, *ast.FencedCodeBlock, *ast.HTMLBlock, *ast.LinkReferenceDefinition, *ext.Table:
			r, err := nodeSpan(s, n)
			if err != nil {
				return ast.WalkStop, err
			}
			spans = append(spans, r)
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	if err != nil {
		return nil, nil, err
	}
	// 先确定完整语法范围，再识别其余文字中的裸地址。
	slices.SortFunc(spans, func(a, b span) int { return a.start - b.start })
	var all []span
	addAddresses := func(from, to int) {
		for _, v := range address.FindAllStringIndex(s[from:to], -1) {
			all = append(all, span{from + v[0], from + v[1], ast.KindAutoLink})
		}
	}
	cursor := 0
	for _, r := range spans {
		if r.start < cursor {
			return nil, nil, errStructure
		}
		addAddresses(cursor, r.start)
		all = append(all, r)
		cursor = r.end
	}
	addAddresses(cursor, len(s))
	return root, all, nil
}
