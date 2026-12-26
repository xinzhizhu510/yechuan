package aimarkdown

import (
	"strings"

	"github.com/yuin/goldmark/ast"
)

// LiteralMasks 避免单独一行的脱敏值被渲染成水平分隔线。根据原文的
// 语法和行号判断，不改动已有分隔线、代码、表格或链接内部的星号。
func LiteralMasks(original, masked string) string {
	const mask = "*****"
	if !strings.Contains(masked, mask) || strings.Count(original, "\n") != strings.Count(masked, "\n") {
		return masked
	}
	root, spans, err := inspect(original)
	if err != nil {
		return masked
	}
	lines := strings.SplitAfter(masked, "\n")
	i, index := 0, 0
	// 只处理普通段落。按原始偏移推进，避免密钥长度变化使后续行错位。
	block := root.FirstChild()
	for line := range strings.SplitAfterSeq(original, "\n") {
		current := lines[index]
		index++
		start := i
		i += len(line)
		if strings.TrimSpace(current) != mask || strings.TrimSpace(line) == mask {
			continue
		}
		for len(spans) > 0 && spans[0].end <= start {
			spans = spans[1:]
		}
		if len(spans) > 0 && spans[0].start < i {
			continue
		}
		for block != nil && block.NextSibling() != nil && block.NextSibling().Pos() < i {
			block = block.NextSibling()
		}
		if block == nil || block.Kind() != ast.KindParagraph || block.Pos() >= i {
			continue
		}
		lines[index-1] = strings.Replace(current, mask, "`*****`", 1)
	}
	return strings.Join(lines, "")
}
