package aimarkdown

import (
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// CheckMerge 在完整草稿上复核。单独合法的片段与两侧拼接后可能形成
// 新的链接或激活选区外的引用定义，不能只检查候选本身。
func CheckMerge(before, after string, allowCode bool) error {
	if !allowCode {
		_, a, err := inspect(before)
		if err != nil {
			return err
		}
		_, b, err := inspect(after)
		if err != nil {
			return err
		}
		if !(&Protected{before, a}).sameSpans(&Protected{after, b}) {
			return errMarker
		}
		return nil
	}

	// 起草和插入允许新代码与表格。原有资源可随旧段落删减，
	// 但不能复制、改目标、把链接改成图片，或在新表格里藏入资源。
	available := make(map[resource]int)
	if err := resources(before, func(r resource) error { available[r]++; return nil }); err != nil {
		return err
	}
	return resources(after, func(r resource) error {
		if available[r] == 0 {
			return errUnsafe
		}
		available[r]--
		return nil
	})
}

type resource struct {
	kind        ast.NodeKind
	raw, target string
}

func resources(s string, use func(resource) error) error {
	if !utf8.ValidString(s) || strings.IndexByte(s, 0) >= 0 {
		return errStructure
	}
	root := markdown.Parse(text.NewReader([]byte(s)))
	return ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		var target string
		switch v := n.(type) {
		case *ast.CodeSpan, *ast.CodeBlock, *ast.FencedCodeBlock:
			return ast.WalkSkipChildren, nil
		case *ast.Link:
			target = string(v.Destination)
		case *ast.Image:
			target = string(v.Destination)
		case *ast.RawHTML, *ast.HTMLBlock, *ast.AutoLink, *ast.LinkReferenceDefinition:
		case *ast.Text:
			raw := s[v.Segment.Start:v.Segment.Stop]
			for _, url := range address.FindAllString(raw, -1) {
				if err := use(resource{kind: ast.KindAutoLink, raw: url}); err != nil {
					return ast.WalkStop, err
				}
			}
			return ast.WalkContinue, nil
		default:
			return ast.WalkContinue, nil
		}
		r, err := nodeSpan(s, n)
		if err != nil {
			return ast.WalkStop, err
		}
		if err = use(resource{n.Kind(), s[r.start:r.end], target}); err != nil {
			return ast.WalkStop, err
		}
		return ast.WalkContinue, nil
	})
}
