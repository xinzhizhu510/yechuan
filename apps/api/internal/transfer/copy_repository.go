package transfer

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"yechuan/internal/core"
)

// 已归档的原件仍可读取。锁定原文集直到副本写完，期间文档、目录和成员权限不能变更。
func (r exportRepository) lockPersonal(ctx context.Context, uid string) error {
	var row struct{ ID string }
	err := r.tx.WithContext(ctx).Table("books").Select("id").
		Where("id=? AND owner_id=? AND space_id=? AND deleted=0", r.book, uid, uid).
		Clauses(clause.Locking{Strength: clause.LockingStrengthShare}).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return core.Error(404, "book_not_found", "个人文集不存在或无权访问")
	}
	return err
}

func (r exportRepository) checkCopyID(ctx context.Context, id string) error {
	var n int64
	if err := r.tx.WithContext(ctx).Table("books").Where("id=?", id).Count(&n).Error; err != nil {
		return err
	}
	if n != 0 {
		return core.Error(409, "duplicate", "该预览已复制，请到目标团队查看")
	}
	return nil
}
