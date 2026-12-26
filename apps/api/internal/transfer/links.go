package transfer

import (
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

var linkMarkdown = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.TaskList))

type linkEdit struct {
	start, end int
	value      string
}

// 只重写解析器识别的链接目标。按字节位置替换，保留围栏、示例、标题和换行，
// 多处共用的引用定义只修改一次，未被使用的定义不授予资源权限。
func rewriteLinks(body string, rewrite func(string, bool) string) string {
	if !strings.Contains(body, "[") {
		return body
	}
	source := []byte(body)
	root := linkMarkdown.Parser().Parse(text.NewReader(source))
	var edits []linkEdit
	seen := make(map[int]bool)
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		var dst []byte
		image := false
		switch node := n.(type) {
		case *ast.Link:
			dst = node.Destination
		case *ast.Image:
			dst = node.Destination
			image = true
		default:
			return ast.WalkContinue, nil
		}
		// Goldmark 的 Destination 是源码子切片。校验首字节地址后才使用偏移，
		// 不在全文中搜索相同字串，以免误改代码或同名的未使用定义。
		at := cap(source) - cap(dst)
		if len(dst) == 0 || at < 0 || at > len(source)-len(dst) || &source[at] != &dst[0] || seen[at] {
			return ast.WalkContinue, nil
		}
		seen[at] = true
		old := string(dst)
		if changed := rewrite(old, image); changed != old {
			edits = append(edits, linkEdit{at, at + len(dst), changed})
		}
		return ast.WalkContinue, nil
	})
	return applyEdits(body, edits)
}

func applyEdits(body string, edits []linkEdit) string {
	if len(edits) == 0 {
		return body
	}
	slices.SortFunc(edits, func(a, b linkEdit) int { return a.start - b.start })
	var out strings.Builder
	cursor := 0
	for _, edit := range edits {
		if edit.start < cursor || edit.end > len(body) {
			continue
		}
		out.WriteString(body[cursor:edit.start])
		out.WriteString(edit.value)
		cursor = edit.end
	}
	out.WriteString(body[cursor:])
	return out.String()
}
