package transfer

import (
	"bytes"
	"context"
	"strconv"
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/lexer"
	"github.com/goccy/go-yaml/parser"
	"github.com/goccy/go-yaml/token"
)

// 旧版清单只有 name、file 和 children，新版还包含 id、editor_mode 与 parent_doc。
// 忽略 project_role 等源站授权字段，新文集由调用者设为私有。
type mrProject struct {
	Name        string  `yaml:"project_name"`
	Description string  `yaml:"project_desc"`
	TOC         []mrDoc `yaml:"toc"`
}

type mrDoc struct {
	Name       string  `yaml:"name"`
	Title      string  `yaml:"title"`
	File       string  `yaml:"file"`
	ID         string  `yaml:"id"`
	EditorMode string  `yaml:"editor_mode"`
	Parent     string  `yaml:"parent_doc"`
	Children   []mrDoc `yaml:"children"`
}

func decodeMrDoc(ctx context.Context, data []byte, out *mrProject) error {
	// 限制词法分析开销。展开锚点、别名和自定义标签并非读取 MrDoc 所需。
	indicators := 0
	for _, c := range data {
		switch c {
		case '[', ']', '{', '}', ':', ',', '&', '*', '!', '-', '?', '\n':
			indicators++
		}
	}
	if indicators > 64000 {
		return archiveLimit("MrDoc 目录清单过于复杂")
	}
	tokens := lexer.Tokenize(string(data))
	if len(tokens) > 32000 {
		return archiveLimit("MrDoc 目录清单过于复杂")
	}
	flow := 0
	for _, tk := range tokens {
		switch tk.Type {
		case token.AnchorType, token.AliasType, token.MergeKeyType, token.TagType, token.DirectiveType:
			return invalidArchive("MrDoc 清单不支持 YAML 锚点、别名或特殊标签")
		case token.MappingStartType, token.SequenceStartType:
			flow++
		case token.MappingEndType, token.SequenceEndType:
			flow--
		}
		if flow < 0 || flow > 2*maxArchiveDepth+2 || tk.Position.IndentNum > maxArchiveDepth*8 ||
			tk.Type == token.SequenceEntryType && tk.Position.Column > maxArchiveDepth*8 {
			return invalidArchive("MrDoc 清单嵌套层级异常")
		}
	}
	tree, err := parser.Parse(tokens, 0)
	if err != nil || len(tree.Docs) != 1 || tree.Docs[0].Body == nil {
		return invalidArchive("MrDoc 目录清单不是有效的单本文集 YAML 文件")
	}
	decoder := yaml.NewDecoder(bytes.NewReader(nil))
	if err := decoder.DecodeFromNodeContext(ctx, tree.Docs[0].Body, out); err != nil || out.TOC == nil {
		return invalidArchive("无法读取 MrDoc 目录清单，请检查 toc 和子文档格式")
	}
	return nil
}

func numericID(value string) string {
	n, err := strconv.ParseUint(value, 10, 64)
	if err != nil || n == 0 {
		return ""
	}
	return strconv.FormatUint(n, 10)
}

func splitMrDocName(file string) (string, string) {
	name := stem(file)
	if i := strings.LastIndexByte(name, '-'); i > 0 {
		if id := numericID(name[i+1:]); id != "" {
			return name[:i], id
		}
	}
	return name, ""
}

func (item mrDoc) sourceID() string {
	if id := numericID(item.ID); id != "" {
		return id
	}
	_, suffix := splitMrDocName(item.File)
	return suffix
}

// 当清单只保留扁平列表时，按 parent_doc 恢复层级。已有 children 时以显式顺序为准。
func (b *archiveBuilder) mrRoots(items []mrDoc) ([]mrDoc, map[string][]mrDoc) {
	ids := map[string]int{}
	for _, item := range items {
		if len(item.Children) > 0 {
			return items, nil
		}
		ids[item.sourceID()]++
	}
	group := map[string][]mrDoc{}
	for _, item := range items {
		parent := numericID(item.Parent)
		if parent != "" && ids[parent] != 1 {
			b.warn("missing_parent", cleanTitle(item.Name, 255), "无法唯一定位父文档，已移至根目录")
			parent = ""
		}
		group[parent] = append(group[parent], item)
	}
	roots := group[""]
	delete(group, "")
	return roots, group
}

func (b *archiveBuilder) mrdoc(ctx context.Context, data []byte) error {
	var m mrProject
	if err := decodeMrDoc(ctx, data, &m); err != nil {
		return err
	}
	if m.Name != "" {
		b.Name = m.Name
	}
	b.Description = m.Description
	if len(m.TOC) > maxArchiveNodes {
		return archiveLimit("MrDoc 清单不能超过 500 项")
	}
	roots, flat := b.mrRoots(m.TOC)
	count := 0
	var walk func([]mrDoc, int, int) error
	walk = func(items []mrDoc, parent, depth int) error {
		for _, item := range items {
			if err := ctx.Err(); err != nil {
				return err
			}
			count++
			if count > maxArchiveNodes || depth > maxArchiveDepth {
				return archiveLimit("MrDoc 清单不能超过 500 项或 64 层")
			}
			if flat != nil {
				item.Children = flat[item.sourceID()]
			}
			next, err := b.mrDocument(item, parent)
			if err != nil {
				return err
			}
			if err := walk(item.Children, next, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(roots, -1, 1); err != nil {
		return err
	}
	if flat != nil && count != len(m.TOC) {
		return invalidArchive("MrDoc 清单中的父子关系存在循环")
	}
	return nil
}

func (b *archiveBuilder) mrDocument(item mrDoc, parent int) (int, error) {
	title := item.Name
	if title == "" {
		title = item.Title
	}
	id := item.sourceID()
	file := item.File
	if file == "" && title != "" {
		// 部分旧清单没有 file，只尝试两种标准命名，不模糊猜测其他文件。
		if id != "" {
			if p := title + "-" + id + ".md"; b.Files[p] != nil {
				file = p
			}
		}
		if file == "" && b.Files[title+".md"] != nil {
			file = title + ".md"
		}
	}
	if file != "" {
		name, err := archivePath(file)
		if err != nil {
			return -1, err
		}
		file = name
		if title == "" {
			title, _ = splitMrDocName(file)
		}
		body, ok, err := b.readMarkdown(file)
		if err != nil {
			return -1, err
		}
		if ok {
			switch item.EditorMode {
			case "", "1", "2":
			case "3":
				b.warn("rich_text", file, "富文本按源码导入，请核对排版")
			default:
				b.warn("unsupported_mode", file, "特殊编辑器内容按原文保留，需人工核对")
			}
			return b.add(entry{Path: file, Title: title, SourceID: id, Body: body, Kind: "doc", Parent: parent})
		}
	} else if len(item.Children) == 0 {
		b.warn("missing_document", cleanTitle(title, 255), "清单项缺少对应文件，已跳过该文档")
	}
	if len(item.Children) > 0 {
		// 上级文件损坏或未随包导出时保留下级所在的目录。
		return b.add(entry{Title: title, Kind: "folder", Parent: parent})
	}
	return parent, nil
}

func (b *archiveBuilder) checkSourceIDs() {
	seen := map[string]int{}
	for i, e := range b.Entries {
		if e.SourceID == "" {
			continue
		}
		if first, ok := seen[e.SourceID]; ok {
			b.warn("duplicate_id", e.Path, "MrDoc 文档编号重复，相关站内引用需要人工核对")
			b.Entries[first].SourceID = ""
			b.Entries[i].SourceID = ""
		} else {
			seen[e.SourceID] = i
		}
	}
}
