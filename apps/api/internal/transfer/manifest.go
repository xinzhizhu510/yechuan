package transfer

import (
	"context"
	"encoding/json"
)

// 页川文集包只包含目录关系和所选版本，不将旧站的账号、权限或发布状态带入新文集。
type yechuanManifest struct {
	Format      string        `json:"format"`
	Version     int           `json:"version"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	Items       []yechuanItem `json:"items"`
}

type yechuanItem struct {
	Kind   string `json:"kind"`
	Title  string `json:"title"`
	Path   string `json:"path"`
	Parent int    `json:"parent"`
}

func (b *archiveBuilder) yechuan(ctx context.Context, data []byte) error {
	var m yechuanManifest
	if err := json.Unmarshal(data, &m); err != nil || m.Format != "yechuan" || m.Version != 1 {
		return invalidArchive("页川文集清单格式或版本不受支持")
	}
	if len(m.Items) > maxArchiveNodes {
		return archiveLimit("每次最多导入 500 个文档和目录")
	}
	b.Name, b.Description = m.Name, m.Description
	for i, item := range m.Items {
		if err := ctx.Err(); err != nil {
			return err
		}
		if item.Parent < -1 || item.Parent >= i || (item.Kind != "doc" && item.Kind != "folder") {
			return invalidArchive("页川文集目录的节点类型或层级有误")
		}
		e := entry{Kind: item.Kind, Title: item.Title, Parent: item.Parent}
		if item.Kind == "doc" {
			file, err := archivePath(item.Path)
			if err != nil {
				return err
			}
			body, ok, err := b.readMarkdown(file)
			if err != nil {
				return err
			}
			if !ok {
				return invalidArchive("页川文集中的文档缺失、重复或编码不正确，请重新导出")
			}
			e.Path, e.Body = file, body
		} else if item.Path != "" {
			return invalidArchive("页川目录项不应引用文件")
		}
		if _, err := b.add(e); err != nil {
			return err
		}
	}
	return nil
}
