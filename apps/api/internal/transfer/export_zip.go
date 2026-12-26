package transfer

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"unicode/utf8"

	"yechuan/internal/core"
)

// 文件名不作为路径解析。保留原始 Unicode 标题，并处理跨平台不允许的文件名。
func exportName(name string, limit int) string {
	name = strings.Map(func(r rune) rune {
		if unsafeRune(r) || strings.ContainsRune("/\\:*?\"<>|", r) {
			return '_'
		}
		return r
	}, name)
	name = strings.Trim(name, " .")
	if name == "" {
		return "未命名"
	}
	stem, _, _ := strings.Cut(name, ".")
	stem = strings.ToUpper(strings.TrimSpace(stem))
	switch stem {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		name = "_" + name
	default:
		if strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT") {
			if utf8.RuneCountInString(stem) == 4 && strings.Contains("0123456789¹²³", stem[3:]) {
				name = "_" + name
			}
		}
	}
	if len(name) > limit {
		for !utf8.RuneStart(name[limit]) {
			limit--
		}
		name = strings.TrimRight(name[:limit], " .")
	}
	return name
}

func (p *exportPlan) linkRewriter(bookID string) func(string, bool) string {
	// 仅对解析到的 Markdown 目标做映射。ZIP 文件路径是 UTF-8，正文中的 URL 需转义一次。
	doc := "#book/" + bookID + "/"
	asset := "/api/books/" + bookID + "/assets/"
	links := make(map[string]string, len(p.docs)+len(p.media))
	for prefix, entries := range map[string]map[string]string{doc: p.docs, asset: p.media} {
		for id, path := range entries {
			links[prefix+id] = strings.ReplaceAll((&url.URL{Path: path}).EscapedPath(), "&", "%26")
		}
	}
	return func(target string, _ bool) string {
		if relative, ok := links[target]; ok {
			return relative
		}
		if strings.HasPrefix(target, doc) || strings.HasPrefix(target, asset) {
			// 不向导出包写入缺失或当前不可见的目标标识，仅保留链接文字。
			return "#"
		}
		return target
	}
}

type exportBuffer struct {
	ctx  context.Context
	data bytes.Buffer
}

func (b *exportBuffer) Write(data []byte) (int, error) {
	if err := b.ctx.Err(); err != nil {
		return 0, err
	}
	if len(data) > maxArchiveSize-b.data.Len() {
		return 0, core.Error(413, "export_size", "文集压缩包超过 32 MiB，请缩小导出范围")
	}
	return b.data.Write(data)
}

type exportStream func(ctx context.Context, assets bool, write func(string, []byte) error) error

func (p *exportPlan) pack(ctx context.Context, bookID string, stream exportStream) (core.File, error) {
	var empty core.File
	meta, err := json.MarshalIndent(p.manifest, "", "  ")
	if err != nil {
		return empty, err
	}
	if len(meta) > maxManifestSize || int64(len(meta))+p.size > maxExpandedSize {
		return empty, exportLimit()
	}
	out := &exportBuffer{ctx: ctx}
	w := zip.NewWriter(out)
	remaining := maxExpandedSize
	write := func(name string, content []byte) error {
		if len(content) > remaining {
			return exportLimit()
		}
		remaining -= len(content)
		file, err := w.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate})
		if err != nil {
			return err
		}
		_, err = file.Write(content)
		return err
	}
	if err := write("yechuan.json", meta); err != nil {
		return empty, err
	}
	rewrite := p.linkRewriter(bookID)
	links := 0
	convert := func(target string, image bool) string {
		links++
		return rewrite(target, image)
	}
	for _, assets := range []bool{false, true} {
		files := p.docs
		if assets {
			files = p.media
		}
		if len(files) == 0 {
			continue
		}
		seen := make(map[string]bool, len(files))
		err := stream(ctx, assets, func(id string, data []byte) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if files[id] == "" || seen[id] {
				return exportInconsistent()
			}
			seen[id] = true
			if !assets {
				body := rewriteLinks(string(data), convert)
				if links > maxTransferLinks {
					return core.Error(413, "export_links", "文集链接数超过 50000，无法生成可重新导入的文集包")
				}
				if len(body) > 1<<20 {
					return core.Error(413, "export_document_size", "转换相对链接后单篇文档超过 1 MiB")
				}
				data = []byte(body)
			}
			return write(files[id], data)
		})
		if err != nil {
			return empty, err
		}
		if len(seen) != len(files) {
			return empty, exportInconsistent()
		}
	}
	if err := w.Close(); err != nil {
		return empty, err
	}
	// 下载文件名明示草稿，避免误发或与保留的 MrDoc 原包重名。
	suffix := "-页川-发布版.zip"
	if p.latest {
		suffix = "-页川-含草稿.zip"
	}
	return core.File{Name: exportName(p.manifest.Name, 180) + suffix, MediaType: "application/zip", Data: out.data.Bytes()}, nil
}
