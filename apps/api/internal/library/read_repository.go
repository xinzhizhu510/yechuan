package library

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

// nodes 只加载目录元数据。读者侧仅连接发布快照，未发布节点只参与服务端的父路径计算。
func (r repository) nodes(ctx context.Context, id string, editor, manager bool) ([]node, error) {
	q := r.tx.WithContext(ctx).Table("nodes AS n").
		Select(`n.id, n.parent_id, n.kind, n.position, n.trash_root, n.withdrawn,
			IF(?,n.version,n.published) AS version, n.published, IF(?,n.pending,0) AS pending,
			COALESCE(v.title,'') AS title, s.node_id IS NOT NULL AS starred`, editor, editor).
		Joins("LEFT JOIN node_versions AS v ON v.node_id = n.id AND v.version = IF(?,n.version,n.published)", editor).
		Joins("LEFT JOIN node_stars AS s ON s.node_id = n.id AND s.user_id = ?", r.uid).
		Where("n.book_id = ?", r.book)
	if !manager {
		q = q.Where("n.trash_root = ''")
	}
	if id != "" && editor {
		q = q.Where("n.id = ?", id)
	}
	items := make([]node, 0)
	if err := q.Order("n.position, n.id").Find(&items).Error; err != nil {
		return nil, err
	}
	for i := range items {
		items[i].Deleted = items[i].TrashRoot != ""
	}
	return items, nil
}

func (r repository) activeVersions(ctx context.Context, id string) *gorm.DB {
	return r.tx.WithContext(ctx).Table("node_versions AS v").
		Joins("JOIN nodes AS n ON n.id = v.node_id").
		Where("n.book_id = ? AND n.id = ? AND n.trash_root = ''", r.book, id)
}

func (r repository) snapshot(ctx context.Context, n node) (document, error) {
	var snapshot versionRecord
	err := r.activeVersions(ctx, n.ID).Select("v.title, v.body").
		Where("v.version = ?", n.Version).Take(&snapshot).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return document{}, missing()
	}
	if err != nil {
		return document{}, err
	}
	n.Title = snapshot.Title
	return document{node: n, Body: snapshot.Body}, nil
}

func (r repository) versions(ctx context.Context, id string) ([]revision, error) {
	var items []revision
	err := r.activeVersions(ctx, id).
		Select("v.version, v.title, u.name AS author, v.created_at").
		Joins("JOIN users AS u ON u.id = v.author_id").
		Order("v.version DESC").Find(&items).Error
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, missing()
	}
	return items, nil
}
