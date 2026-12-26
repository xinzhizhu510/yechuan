package team

import (
	"context"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"yechuan/internal/core"
)

func activeTeamUser(ctx context.Context, tx *gorm.DB, space, name string) (string, error) {
	var u core.User
	err := tx.WithContext(ctx).Table("users AS u").Select("u.id").
		Joins("JOIN space_members sm ON sm.user_id=u.id AND sm.space_id=? AND sm.status='active'", space).
		Where("u.name=? AND u.disabled=0", name).Clauses(clause.Locking{Strength: clause.LockingStrengthShare}).Take(&u).Error
	return u.ID, err
}

func checkBookOwner(ctx context.Context, tx *gorm.DB, bookID string) error {
	var owners int64
	err := tx.WithContext(ctx).Table("books AS b").
		Joins("JOIN space_members AS sm ON sm.space_id=b.space_id AND sm.user_id=b.owner_id AND sm.status='active'").
		Joins("JOIN users AS u ON u.id=sm.user_id AND u.disabled=0").
		Where("b.id=?", bookID).Count(&owners).Error
	if err != nil {
		return err
	}
	if owners == 0 {
		return core.Error(403, "handover_pending", "负责人已失去团队权限，请先完成文集交接")
	}
	return nil
}
