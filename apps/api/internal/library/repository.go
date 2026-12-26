package library

import (
	"context"

	"gorm.io/gorm"

	"yechuan/internal/core"
)

// repository 绑定已通过鉴权的文集、账号和请求事务，调用方不能指定其他文集。
type repository struct {
	tx   *gorm.DB
	book string
	uid  string
}

func (r repository) audit(ctx context.Context, action, object string) error {
	return core.Audit(ctx, r.tx, r.uid, action, r.book, object)
}

// 写入之前已锁定文集。目标行缺失或版本变化都应回滚，避免生成孤立快照或虚假审计。
func checkAffected(result *gorm.DB) error {
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return conflict("节点已变更，请刷新目录后重试")
	}
	return nil
}

func (r repository) bookNodes(ctx context.Context) *gorm.DB {
	return r.tx.WithContext(ctx).Model(&nodeRecord{}).Where("book_id = ?", r.book)
}

func (r repository) activeNode(ctx context.Context, id string) *gorm.DB {
	return r.bookNodes(ctx).Where("id = ? AND trash_root = ''", id)
}

func (r repository) nextPosition(ctx context.Context) (int, error) {
	var pos int
	err := r.bookNodes(ctx).Select("COALESCE(MAX(position),0)+1").Scan(&pos).Error
	return pos, err
}

func (r repository) insertNode(ctx context.Context, id, parent, kind string, published bool) error {
	pos, err := r.nextPosition(ctx)
	if err != nil {
		return err
	}
	record := nodeRecord{
		ID: id, BookID: r.book, ParentID: parent, Kind: kind, Position: pos, Version: 1,
	}
	if published {
		record.Published = record.Version
	}
	return checkAffected(r.tx.WithContext(ctx).Create(&record))
}

func (r repository) insertVersion(ctx context.Context, id string, version int, title, body string) error {
	return checkAffected(r.tx.WithContext(ctx).Create(&versionRecord{
		NodeID: id, Version: version, Title: title, Body: body, AuthorID: r.uid,
	}))
}

func (r repository) advanceVersion(ctx context.Context, n node, next int) error {
	return checkAffected(r.activeNode(ctx, n.ID).Where("version = ?", n.Version).
		Updates(map[string]any{"version": next, "published": n.Published}))
}

func (r repository) setPublication(ctx context.Context, n node) error {
	// 撤下、驳回和再次发布都需要写入零值，不能让 ORM 忽略 0 和 false。
	return checkAffected(r.activeNode(ctx, n.ID).Where("version = ?", n.Version).
		Updates(map[string]any{"published": n.Published, "pending": n.Pending, "withdrawn": n.Withdrawn}))
}

func (r repository) setStar(ctx context.Context, id string, starred bool) error {
	star := starRecord{UserID: r.uid, NodeID: id}
	if starred {
		return checkAffected(r.tx.WithContext(ctx).Create(&star))
	}
	return checkAffected(r.tx.WithContext(ctx).Delete(&star))
}
