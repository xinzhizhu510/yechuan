package library

import (
	"context"

	"gorm.io/gorm"
)

func (r repository) restore(ctx context.Context, id string) error {
	return checkAffected(r.bookNodes(ctx).Where("trash_root = ?", id).Update("trash_root", ""))
}

func (r repository) trash(ctx context.Context, root, id string) error {
	return checkAffected(r.activeNode(ctx, id).Updates(map[string]any{"trash_root": root, "pending": 0}))
}

func (r repository) move(ctx context.Context, id, parent string) error {
	// 与新建使用同一排序范围，避免恢复回收站内容后出现重复位置。
	pos, err := r.nextPosition(ctx)
	if err != nil {
		return err
	}
	return checkAffected(r.activeNode(ctx, id).Updates(map[string]any{"parent_id": parent, "position": pos}))
}

func (r repository) swap(ctx context.Context, a, b node) error {
	result := r.bookNodes(ctx).
		Where("id IN ? AND parent_id = ? AND trash_root = ''", []string{a.ID, b.ID}, a.ParentID).
		Update("position", gorm.Expr("CASE WHEN id = ? THEN ? ELSE ? END", a.ID, b.Position, a.Position))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 2 {
		return conflict("目录排序已变更，请刷新后重试")
	}
	return nil
}
