package transfer

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"yechuan/internal/core"
	"yechuan/internal/team"
)

const maxTransferLinks = 50000

// exportBook 由统一的只读事务入口调用。可导出的版本范围只取决于当前文集权限。
func exportBook(ctx context.Context, tx *gorm.DB, u core.User, bookID, scope string) (core.File, error) {
	if !core.ValidID(bookID) {
		return core.File{}, core.Error(404, "book_not_found", "文集不存在或无权访问")
	}
	r := exportRepository{tx: tx, book: bookID, latest: scope == "latest"}
	info, err := r.metadata(ctx, u.ID)
	if err != nil {
		return core.File{}, err
	}
	if err := team.RequireExport(ctx, tx, u.ID); err != nil {
		return core.File{}, err
	}
	if err := info.authorize(scope); err != nil {
		return core.File{}, err
	}
	nodes, err := r.nodes(ctx)
	if err != nil {
		return core.File{}, err
	}
	plan, err := planExport(ctx, info, nodes, r.parents)
	if err != nil {
		return core.File{}, err
	}
	assets, err := r.assets(ctx, maxArchiveFiles-1-len(plan.docs))
	if err != nil {
		return core.File{}, err
	}
	if err := plan.addMedia(assets); err != nil {
		return core.File{}, err
	}
	plan.latest = r.latest
	return plan.pack(ctx, bookID, r.stream)
}

func (m exportMetadata) authorize(scope string) error {
	switch scope {
	case "", "published":
		return nil
	case "latest":
		if m.CanEdit {
			return nil
		}
		return core.Error(403, "export_forbidden", "只有编辑成员可以导出包含草稿的最新版本")
	default:
		return core.Error(400, "invalid_export_scope", "请选择已发布版本或最新版本")
	}
}

func exportLimit() error {
	return core.Error(413, "export_limit", "导出内容超过 64 MiB、500 个节点或 2000 个文件的上限")
}

func exportDepth() error {
	return core.Error(413, "export_depth", "文集目录超过 64 层，请调整层级后再导出")
}

func exportInconsistent() error {
	return core.Error(409, "export_inconsistent", "文集目录或资源引用不完整，请核对后重试")
}

type exportPlan struct {
	latest   bool
	manifest yechuanManifest
	docs     map[string]string
	media    map[string]string
	size     int64
}

type exportParents func(context.Context, []string) (map[string]string, error)

// 与工作台一致，隐藏父文档下可读的子节点提升至最近可见祖先。按层批量补查关系。
func promoteExportNodes(ctx context.Context, nodes []exportNode, parents exportParents) error {
	visible := map[string]bool{"": true}
	for _, n := range nodes {
		visible[n.ID] = true
	}
	for depth := 0; ; depth++ {
		var missing []string
		for _, n := range nodes {
			if !visible[n.ParentID] {
				missing = append(missing, n.ParentID)
			}
		}
		if len(missing) == 0 {
			return nil
		}
		if depth >= maxArchiveDepth {
			return exportDepth()
		}
		next, err := parents(ctx, missing)
		if err != nil {
			return err
		}
		for i, n := range nodes {
			if !visible[n.ParentID] {
				id, ok := next[n.ParentID]
				if !ok {
					return exportInconsistent()
				}
				nodes[i].ParentID = id
			}
		}
	}
}

func planExport(ctx context.Context, info exportMetadata, nodes []exportNode, parents exportParents) (*exportPlan, error) {
	if len(nodes) > maxArchiveNodes {
		return nil, exportLimit()
	}
	if err := promoteExportNodes(ctx, nodes, parents); err != nil {
		return nil, err
	}
	p := &exportPlan{
		manifest: yechuanManifest{Format: "yechuan", Version: 1, Name: info.Name, Description: info.Description},
		docs:     make(map[string]string),
		media:    make(map[string]string),
	}
	children := make(map[string][]exportNode)
	for _, n := range nodes {
		p.size += n.Size
		children[n.ParentID] = append(children[n.ParentID], n)
	}
	if p.size > maxExpandedSize {
		return nil, exportLimit()
	}
	// 同级顺序来自 position、id，父级在移动后可能晚于子级返回，清单始终按父先子后输出。
	var walk func(string, int, int) error
	walk = func(id string, parent, depth int) error {
		for _, n := range children[id] {
			if depth > maxArchiveDepth {
				return exportDepth()
			}
			index := len(p.manifest.Items)
			item := yechuanItem{Kind: n.Kind, Title: n.Title, Parent: parent}
			if n.Kind == "doc" {
				item.Path = fmt.Sprintf("%03d-%s.md", index+1, exportName(n.Title, 100))
				p.docs[n.ID] = item.Path
			}
			p.manifest.Items = append(p.manifest.Items, item)
			if err := walk(n.ID, index, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk("", -1, 1); err != nil {
		return nil, err
	}
	if len(p.manifest.Items) != len(nodes) {
		return nil, exportInconsistent()
	}
	if len(p.docs) == 0 {
		return nil, core.Error(400, "export_empty", "所选范围没有可导出的文档")
	}
	return p, nil
}

func (p *exportPlan) addMedia(assets []exportAsset) error {
	if 1+len(p.docs)+len(assets) > maxArchiveFiles {
		return exportLimit()
	}
	for i, a := range assets {
		if a.Size > 5<<20 {
			return core.Error(413, "export_asset_size", "单个附件超过 5 MiB，无法生成可重新导入的文集包")
		}
		p.size += a.Size
		if p.size > maxExpandedSize {
			return exportLimit()
		}
		// 每个资源独占目录，同名、大小写相同或 Unicode 等价的附件均不会互相覆盖。
		p.media[a.ID] = fmt.Sprintf("media/%04d/%s", i+1, exportName(a.Name, 255))
	}
	return nil
}
