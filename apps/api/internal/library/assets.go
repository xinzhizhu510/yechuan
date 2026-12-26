package library

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"

	"yechuan/internal/core"
)

const maxAssetSize = 5 << 20
const attachment = "application/octet-stream"

func decodeUpload(name, data string) (core.File, error) {
	var file core.File
	if len(data) > base64.StdEncoding.EncodedLen(maxAssetSize) {
		return file, core.Error(413, "asset_size", "单个文件不能超过 5 MiB")
	}
	content, err := base64.StdEncoding.Strict().DecodeString(data)
	if err != nil {
		return file, core.Error(400, "asset_content", "文件为空或内容格式错误")
	}
	return ValidateFile(name, content)
}

// ValidateFile 使迁移文件与编辑器上传执行相同的文件名、大小和位图检查。
func ValidateFile(name string, content []byte) (core.File, error) {
	var file core.File
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || len(name) > 255 || !utf8.ValidString(name) || strings.ContainsAny(name, "/\\:") || strings.IndexFunc(name, func(r rune) bool {
		return unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control)
	}) >= 0 {
		return file, core.Error(400, "asset_name", "文件名无效，或超过 255 字节")
	}
	if len(content) == 0 {
		return file, core.Error(400, "asset_content", "文件为空或内容格式错误")
	}
	if len(content) > maxAssetSize {
		return file, core.Error(413, "asset_size", "单个文件不能超过 5 MiB")
	}
	// 以二进制内容识别格式，避免将 SVG、HTML 或伪造图片作为活动内容内联。
	mediaType := attachment
	config, format, err := image.DecodeConfig(bytes.NewReader(content))
	if err == nil && (format == "png" || format == "jpeg" || format == "gif") {
		if config.Width <= 0 || config.Height <= 0 || config.Width > 40000000/config.Height {
			return file, core.Error(400, "asset_dimensions", "图片尺寸无效或超过 4000 万像素")
		}
		mediaType = "image/" + format
	}
	return core.File{Name: name, MediaType: mediaType, Data: content}, nil
}

func (s service) upload(ctx context.Context, nodeID string, in uploadRequest) (uploadResult, error) {
	if !s.editor() {
		return uploadResult{}, forbidden()
	}
	n, err := s.lookup(ctx, nodeID)
	if err != nil {
		return uploadResult{}, err
	}
	if n.Deleted || n.Kind != "doc" {
		return uploadResult{}, missing()
	}
	file, err := decodeUpload(in.Name, in.Data)
	if err != nil {
		return uploadResult{}, err
	}
	id := core.ID()
	if err = s.repo.insertAsset(ctx, id, n.ID, file); err != nil {
		return uploadResult{}, err
	}
	if err = s.repo.audit(ctx, "asset.upload", id); err != nil {
		return uploadResult{}, err
	}
	return uploadResult{URL: "/api/books/" + s.repo.book + "/assets/" + id, Name: file.Name, Image: file.MediaType != attachment}, nil
}

func (s service) download(ctx context.Context, id string) (core.File, error) {
	return s.repo.asset(ctx, id, s.editor())
}

var markdown = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.TaskList))

func assetIDs(body, book string) ([]string, error) {
	const prefix = "/api/books/"
	if !strings.Contains(body, prefix) {
		return nil, nil
	}
	root := markdown.Parser().Parse(text.NewReader([]byte(body)))
	var ids []string
	seen := make(map[string]bool)
	err := ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		var dst string
		switch node := n.(type) {
		case *ast.Link:
			dst = string(node.Destination)
		case *ast.Image:
			dst = string(node.Destination)
		default:
			return ast.WalkContinue, nil
		}
		rest, ok := strings.CutPrefix(dst, prefix)
		if !ok {
			return ast.WalkContinue, nil
		}
		b, id, ok := strings.Cut(rest, "/assets/")
		if !ok {
			return ast.WalkContinue, nil
		}
		if b != book || !core.ValidID(id) {
			return ast.WalkStop, invalid("请使用当前文集的图片或附件地址")
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
		return ast.WalkContinue, nil
	})
	return ids, err
}

// 保存、还原历史和复制节点都经由 appendVersion 写入不可变引用。只解析实际的
// Markdown 图片、链接，示例代码、纯文本地址和未使用的链接定义不授予读取权。
func (s service) linkAssets(ctx context.Context, id string, version int, body string) error {
	ids, err := assetIDs(body, s.repo.book)
	if err != nil || len(ids) == 0 {
		return err
	}
	count, err := s.repo.visibleAssetCount(ctx, ids, s.editor())
	if err != nil {
		return err
	}
	if count != len(ids) {
		return invalid("图片或附件已失效，请重新上传")
	}
	return s.repo.linkAssets(ctx, id, version, ids)
}
