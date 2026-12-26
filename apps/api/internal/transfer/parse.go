package transfer

import (
	"bytes"
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode/utf8"
)

type archiveBuilder struct {
	*archive
	documents int
	depths    []int
	siblings  map[int]map[string]bool
	listed    map[string]bool
}

func newArchiveBuilder(a *archive) *archiveBuilder {
	return &archiveBuilder{archive: a, siblings: map[int]map[string]bool{}, listed: map[string]bool{}}
}

func (b *archiveBuilder) warn(code, file, message string) {
	b.Issues = append(b.Issues, issue{Code: code, Path: file, Message: message})
}

func (b *archiveBuilder) parse(ctx context.Context) error {
	manifest := ""
	for name := range b.Files {
		switch strings.ToLower(name) {
		case "mrdoc.yaml", "mrdoc.yml", "yechuan.json":
			if manifest != "" {
				return invalidArchive("包内有多份文集清单，请一次导入一本文集")
			}
			manifest = name
		}
	}
	if manifest != "" {
		body := trimBOM(b.Files[manifest])
		if len(body) > maxManifestSize {
			return archiveLimit("目录清单不能超过 2 MiB")
		}
		if !utf8.Valid(body) || bytes.IndexByte(body, 0) >= 0 {
			return invalidArchive("目录清单必须使用 UTF-8 编码")
		}
		if strings.EqualFold(manifest, "yechuan.json") {
			b.Format = "yechuan"
			if err := b.yechuan(ctx, body); err != nil {
				return err
			}
		} else {
			b.Format = "mrdoc"
			if err := b.mrdoc(ctx, body); err != nil {
				return err
			}
		}
	}
	name := cleanTitle(b.Name, 120)
	if name != b.Name {
		b.warn("renamed", manifest, "文集名已调整为「"+name+"」")
	}
	b.Name = name
	if utf8.RuneCountInString(b.Description) > 1000 {
		b.Description = truncate(b.Description, 1000)
		b.warn("description_truncated", manifest, "文集简介超过 1000 字，仅保留前 1000 字")
	}
	if b.Format == "yechuan" {
		// 页川包以清单明确区分文章和 Markdown 附件。
		return nil
	}
	if err := b.appendMarkdown(ctx); err != nil {
		return err
	}
	if b.Format == "mrdoc" {
		b.checkSourceIDs()
	}
	return nil
}

func trimBOM(data []byte) []byte {
	return bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
}

func truncate(value string, limit int) string {
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	return strings.TrimSpace(string([]rune(value)[:limit]))
}

func cleanTitle(value string, limit int) string {
	value = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unsafeRune(r) {
			return ' '
		}
		return r
	}, value))
	if value == "" {
		return "未命名"
	}
	return truncate(value, limit)
}

func stem(file string) string {
	return strings.TrimSuffix(path.Base(file), path.Ext(file))
}

func (b *archiveBuilder) add(e entry) (int, error) {
	if len(b.Entries) >= maxArchiveNodes {
		return -1, archiveLimit("每次最多导入 500 个文档和目录")
	}
	depth := 1
	if e.Parent >= 0 {
		depth = b.depths[e.Parent] + 1
	}
	if depth > maxArchiveDepth {
		return -1, archiveLimit("目录及文档层级不能超过 64 层")
	}
	base := cleanTitle(e.Title, 255)
	if base != e.Title {
		b.warn("renamed", e.Path, "标题已调整为「"+base+"」")
	}
	e.Title = base
	siblings := b.siblings[e.Parent]
	if siblings == nil {
		siblings = map[string]bool{}
		b.siblings[e.Parent] = siblings
	}
	for n := 2; siblings[e.Title]; n++ {
		suffix := fmt.Sprintf("（%d）", n)
		e.Title = truncate(base, 255-utf8.RuneCountInString(suffix)) + suffix
	}
	if e.Title != base {
		b.warn("duplicate_title", e.Path, "同级重名，已改为「"+e.Title+"」")
	}
	siblings[e.Title] = true
	if e.Kind == "doc" {
		b.documents++
	}
	b.depths = append(b.depths, depth)
	b.Entries = append(b.Entries, e)
	return len(b.Entries) - 1, nil
}

// 区别单个文件有问题和整包违反导入上限。并非每个名为 .md 的文件都是真实 Markdown。
func (b *archiveBuilder) readMarkdown(file string) (string, bool, error) {
	if b.listed[file] {
		b.warn("duplicate_reference", file, "清单多次引用同一文件，仅保留首次出现的文档")
		return "", false, nil
	}
	b.listed[file] = true
	raw, ok := b.Files[file]
	if !ok {
		b.warn("missing_document", file, "清单中的文档不存在，已跳过该文档")
		return "", false, nil
	}
	// 页川原生包必须往返保留数据库中的完整 UTF-8 正文，包括首个 U+FEFF。
	data := raw
	if b.Format != "yechuan" {
		data = trimBOM(raw)
	}
	if !markdownPath(file) || !utf8.Valid(data) || b.Format != "yechuan" && bytes.IndexByte(data, 0) >= 0 {
		b.warn("unsupported_document", file, "非 UTF-8 Markdown 文件，仅在原包中保留")
		return "", false, nil
	}
	if len(data) > 1<<20 {
		return "", false, archiveLimit("单篇 Markdown 正文不能超过 1 MiB")
	}
	return string(data), true, nil
}

// 未声明层级时按相对路径还原目录。统一排序使预览和提交不受 map 遍历顺序影响。
func (b *archiveBuilder) appendMarkdown(ctx context.Context) error {
	var docs []string
	for name := range b.Files {
		if !markdownPath(name) || b.listed[name] {
			continue
		}
		if b.Format == "mrdoc" && strings.HasPrefix(name, "media/") {
			continue
		}
		docs = append(docs, name)
	}
	slices.Sort(docs)
	folders := map[string]int{}
	for _, name := range docs {
		if err := ctx.Err(); err != nil {
			return err
		}
		body, ok, err := b.readMarkdown(name)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		parent := -1
		prefix := ""
		parts := strings.Split(name, "/")
		for _, part := range parts[:len(parts)-1] {
			prefix += part + "/"
			index, exists := folders[prefix]
			if !exists {
				index, err = b.add(entry{Kind: "folder", Title: part, Path: prefix, Parent: parent})
				if err != nil {
					return err
				}
				folders[prefix] = index
			}
			parent = index
		}
		doc := entry{Kind: "doc", Title: stem(name), Path: name, Parent: parent, Body: body}
		if b.Format == "mrdoc" {
			b.warn("unlisted_document", name, "文档未列入 MrDoc 清单，已按文件路径追加")
			doc.Title, doc.SourceID = splitMrDocName(name)
		}
		if _, err := b.add(doc); err != nil {
			return err
		}
	}
	return nil
}
