package team

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type membership struct {
	BookID string `gorm:"column:book_id;primaryKey"`
	UserID string `gorm:"column:user_id;primaryKey"`
	Role   string `gorm:"column:member_role"`
}

func (membership) TableName() string { return "book_members" }

func memberRole(ctx context.Context, tx *gorm.DB, bookID, userID string) (string, error) {
	var current membership
	// 未授权账户返回空角色，避免将全员可见的默认阅读权限当作成员授权。
	err := tx.WithContext(ctx).Table("books AS b").
		Select("CASE WHEN b.owner_id = ? THEN 'owner' ELSE COALESCE(m.member_role,'') END AS member_role", userID).
		Joins("LEFT JOIN book_members AS m ON m.book_id = b.id AND m.user_id = ?", userID).
		Where("b.id = ?", bookID).Take(&current).Error
	return current.Role, err
}

func putMember(ctx context.Context, tx *gorm.DB, bookID, userID, role string) error {
	grant := membership{BookID: bookID, UserID: userID, Role: role}
	return tx.WithContext(ctx).Clauses(clause.OnConflict{
		DoUpdates: clause.AssignmentColumns([]string{"member_role"}),
	}).Create(&grant).Error
}

func removeMember(ctx context.Context, tx *gorm.DB, bookID, userID string) error {
	return tx.WithContext(ctx).Where("book_id = ? AND user_id = ?", bookID, userID).Delete(&membership{}).Error
}

func clearMembers(ctx context.Context, tx *gorm.DB, bookID string) error {
	return tx.WithContext(ctx).Where("book_id = ?", bookID).Delete(&membership{}).Error
}
