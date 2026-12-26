package transfer

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"io/fs"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"yechuan/internal/core"
)

const (
	maxArchiveSize  = 32 << 20
	maxExpandedSize = 64 << 20
	maxArchiveFiles = 2000
	maxArchiveNodes = 500
	maxArchiveDepth = 64
	maxManifestSize = 2 << 20
)

type archive struct {
	Format, Name, Description string
	Entries                   []entry
	Files                     map[string][]byte
	Issues                    []issue
}

type entry struct {
	Path, Title, Kind, SourceID, Body string
	Parent                            int // 在 Entries 中的下标，上级先于下级，-1 表示文集根。
}

func invalidArchive(message string) error {
	return core.Error(400, "invalid_archive", message)
}

func archiveLimit(message string) error {
	return core.Error(413, "archive_limit", message)
}

func markdownPath(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".md", ".markdown":
		return true
	}
	return false
}

func unsafeRune(r rune) bool {
	return unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control)
}

// 清单和 ZIP 使用同一套相对路径规则。先排除越界路径片段，再统一 ./ 前缀和分隔符。
func archivePath(name string) (string, error) {
	if !utf8.ValidString(name) || len(name) > 2048 || strings.HasPrefix(name, "/") ||
		strings.ContainsAny(name, "\\:") || strings.IndexFunc(name, unsafeRune) >= 0 ||
		strings.Contains("/"+name+"/", "/../") {
		return "", invalidArchive("文件路径无效，请检查 UTF-8 编码和相对路径")
	}
	clean := path.Clean(name)
	if clean == "." {
		return "", invalidArchive("文件路径不能为空")
	}
	if strings.Count(clean, "/") > maxArchiveDepth {
		return "", archiveLimit("文件路径超过 64 层")
	}
	return clean, nil
}

func readZip(ctx context.Context, data []byte) (map[string][]byte, error) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, invalidArchive("ZIP 压缩包无法读取，请重新导出后重试")
	}
	if len(reader.File) > maxArchiveFiles {
		return nil, archiveLimit("ZIP 包内最多 2000 项")
	}
	files := make(map[string][]byte)
	seen := make(map[string]bool)
	remaining := uint64(maxExpandedSize)
	for _, f := range reader.File {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if f.Flags&(1|0x40|0x2000) != 0 || (f.Method != zip.Store && f.Method != zip.Deflate) {
			return nil, invalidArchive("仅支持未加密且采用存储或 Deflate 压缩的 ZIP")
		}
		if kind := f.Mode().Type(); kind != 0 && kind != fs.ModeDir {
			return nil, invalidArchive("ZIP 内不能包含软链接或其他特殊文件")
		}
		if f.Mode().IsDir() && f.Name == "./" {
			continue
		}
		name, err := archivePath(f.Name)
		if err != nil {
			return nil, err
		}
		if seen[name] {
			return nil, invalidArchive("ZIP 内包含重复路径，请处理重名文件后重试")
		}
		seen[name] = true
		if f.UncompressedSize64 > remaining {
			return nil, archiveLimit("ZIP 解压后的总大小不能超过 64 MiB")
		}
		remaining -= f.UncompressedSize64
		if f.Mode().IsDir() || strings.HasPrefix(name, "__MACOSX/") || path.Base(name) == ".DS_Store" {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, invalidArchive("ZIP 文件损坏或压缩方式不受支持")
		}
		// 多读一个字节以触发结尾校验，避免伪造条目大小绕过预算。整个流程不写磁盘。
		content := bytes.NewBuffer(make([]byte, 0, int(f.UncompressedSize64)+bytes.MinRead))
		n, err := content.ReadFrom(io.LimitReader(r, int64(f.UncompressedSize64)+1))
		closeErr := r.Close()
		if err != nil || closeErr != nil || uint64(n) != f.UncompressedSize64 {
			return nil, invalidArchive("ZIP 文件校验失败，请重新导出")
		}
		files[name] = content.Bytes()
	}
	return files, nil
}

// 有些压缩工具会在清单外再包一层文集目录。只移除所有文件共有的第一级。
func unwrap(files map[string][]byte) map[string][]byte {
	prefix := ""
	for name := range files {
		dir, _, ok := strings.Cut(name, "/")
		if !ok || prefix != "" && dir != prefix {
			return files
		}
		prefix = dir
	}
	out := make(map[string][]byte, len(files))
	for name, data := range files {
		out[strings.TrimPrefix(name, prefix+"/")] = data
	}
	return out
}

func parseArchive(ctx context.Context, filename string, data []byte) (*archive, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(data) > maxArchiveSize {
		return nil, archiveLimit("上传文件不能超过 32 MiB")
	}
	if _, err := archivePath(filename); err != nil || path.Base(filename) != filename {
		return nil, invalidArchive("请选择有效的文件名")
	}
	a := &archive{
		Format: "markdown", Name: strings.TrimSuffix(filename, path.Ext(filename)),
		Files: map[string][]byte{filename: data}, Issues: []issue{},
	}
	switch {
	case strings.EqualFold(path.Ext(filename), ".zip"):
		files, err := readZip(ctx, data)
		if err != nil {
			return nil, err
		}
		a.Files = unwrap(files)
	case !markdownPath(filename):
		return nil, invalidArchive("请选择 Markdown 文件或文集 ZIP 压缩包")
	}
	b := newArchiveBuilder(a)
	if err := b.parse(ctx); err != nil {
		return nil, err
	}
	if b.documents == 0 {
		return nil, invalidArchive("未找到可导入的 UTF-8 Markdown 文档，请检查文件和目录清单")
	}
	return a, ctx.Err()
}
