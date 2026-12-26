package library

import (
	"context"
	"strings"

	"gorm.io/gorm"
	"yechuan/internal/core"
)

type ImportNode struct {
	ID, ParentID, Kind, Title, Body string
}
type ImportAsset struct {
	ID, NodeID string
	File       core.File
}

// ImportDrafts 只允许在本事务刚创建的私有空书里执行。先写节点与资源，
// 再按实际正文解析引用，支持前向链接以及多篇文章共用一份文件。
func ImportDrafts(ctx context.Context, tx *gorm.DB, u core.User, book string, nodes []ImportNode, assets []ImportAsset) error {
	s, err := newService(ctx, tx, u.ID, book, true)
	if err != nil {
		return err
	}
	if s.role != "owner" {
		return forbidden()
	}
	if pos, err := s.repo.nextPosition(ctx); err != nil {
		return err
	} else if pos != 1 {
		return conflict("只能导入空文集")
	}
	seen := map[string]string{}
	for _, n := range nodes {
		if !core.ValidID(n.ID) || seen[n.ID] != "" || (n.ParentID != "" && seen[n.ParentID] == "") {
			return invalid("导入目录关系无效")
		}
		if err := validate(n.Kind, strings.TrimSpace(n.Title), n.Body); err != nil {
			return err
		}
		if err := s.repo.insertNode(ctx, n.ID, n.ParentID, n.Kind, n.Kind == "folder"); err != nil {
			return err
		}
		seen[n.ID] = n.Kind
	}
	for _, a := range assets {
		if seen[a.NodeID] != "doc" || !core.ValidID(a.ID) {
			return invalid("导入资源没有对应文档")
		}
		if err := s.repo.insertAsset(ctx, a.ID, a.NodeID, a.File); err != nil {
			return err
		}
		if err := s.repo.audit(ctx, "asset.upload", a.ID); err != nil {
			return err
		}
	}
	for _, n := range nodes {
		if err := s.appendVersion(ctx, n.ID, 1, n.Title, n.Body); err != nil {
			return err
		}
		if err := s.repo.audit(ctx, "node.create", n.ID); err != nil {
			return err
		}
	}
	return nil
}
