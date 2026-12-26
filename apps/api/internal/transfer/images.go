package transfer

import (
	"io"
	"net/url"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
	"golang.org/x/net/html"
)

// 部分 MrDoc Markdown 使用单独的 img 标签调整尺寸。只保留图片地址和
// 替代文字，不把事件、样式和其他标签带入生成的 Markdown。
func markdownImage(tag string) string {
	if len(tag) < 5 || !strings.EqualFold(tag[:4], "<img") {
		return ""
	}
	z := html.NewTokenizer(strings.NewReader(tag))
	if typ := z.Next(); typ != html.StartTagToken && typ != html.SelfClosingTagToken {
		return ""
	}
	token := z.Token()
	if token.Data != "img" || z.Next() != html.ErrorToken || z.Err() != io.EOF {
		return ""
	}
	var dest, alt string
	for _, attr := range token.Attr {
		switch attr.Key {
		case "src":
			dest = attr.Val
		case "alt":
			alt = attr.Val
		}
	}
	u, err := url.Parse(dest)
	if err != nil || dest == "" || u.Host != "" || u.IsAbs() || strings.ContainsAny(dest, "<>\r\n\\") {
		return ""
	}
	if alt == "" {
		alt = "图片"
	}
	alt = strings.NewReplacer("[", "\\[", "]", "\\]", "\\", "\\\\", "\r", " ", "\n", " ").Replace(alt)
	return "![" + alt + "](<" + u.String() + ">)"
}

func convertImages(body string) string {
	if !strings.Contains(strings.ToLower(body), "<img") {
		return body
	}
	src := []byte(body)
	root := linkMarkdown.Parser().Parse(text.NewReader(src))
	var edits []linkEdit
	_ = ast.Walk(root, func(n ast.Node, enter bool) (ast.WalkStatus, error) {
		if !enter {
			return ast.WalkContinue, nil
		}
		var lines *text.Segments
		switch raw := n.(type) {
		case *ast.RawHTML:
			lines = raw.Segments
		case *ast.HTMLBlock:
			lines = raw.Lines()
		default:
			return ast.WalkContinue, nil
		}
		// 只有整块都是独立图片时才转换，避免改动富文本、脚本、注释和代码示例。
		before := len(edits)
		for i := 0; i < lines.Len(); i++ {
			seg := lines.At(i)
			line := body[seg.Start:seg.Stop]
			tag := strings.TrimSpace(line)
			if tag == "" {
				continue
			}
			md := markdownImage(tag)
			if md == "" {
				edits = edits[:before]
				break
			}
			at := seg.Start + strings.Index(line, tag)
			edits = append(edits, linkEdit{at, at + len(tag), md})
		}
		return ast.WalkContinue, nil
	})
	return applyEdits(body, edits)
}
