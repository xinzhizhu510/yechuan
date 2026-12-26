package team

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"yechuan/internal/core"
)

type deviceSession struct {
	ID        string    `json:"id" gorm:"column:id"`
	Device    string    `json:"device" gorm:"column:device"`
	Current   bool      `json:"current" gorm:"column:is_current"`
	StartedAt time.Time `json:"startedAt" gorm:"column:started_at"`
	ExpiresAt time.Time `json:"expiresAt" gorm:"column:expires_at"`
}

func devicesFor(ctx context.Context, tx *gorm.DB, uid string, hash []byte) ([]deviceSession, error) {
	rows := []deviceSession{}
	err := tx.WithContext(ctx).Table("user_sessions").Select("id,device,started_at,expires_at,digest=? AS is_current", hash).
		Where("user_id=? AND expires_at>UTC_TIMESTAMP()", uid).Order("is_current DESC,started_at DESC,id").Find(&rows).Error
	return rows, err
}

func removeSessions(ctx context.Context, tx *gorm.DB, uid string, keep []byte, id string) error {
	query := tx.WithContext(ctx).Where("user_id=?", uid)
	if len(keep) != 0 {
		query = query.Where("digest<>?", keep)
	}
	if id != "" {
		query = query.Where("id=?", id)
	}
	return query.Delete(&sessionRecord{}).Error
}

func updateAccount(ctx context.Context, tx *gorm.DB, uid string, fields map[string]any) error {
	return tx.WithContext(ctx).Table("users").Where("id=?", uid).Updates(fields).Error
}

func lockedCredential(ctx context.Context, tx *gorm.DB, uid string) (credential, error) {
	var c credential
	err := tx.WithContext(ctx).Select("salt,password_hash,iterations").
		Clauses(clause.Locking{Strength: clause.LockingStrengthShare}).Where("id=? AND disabled=0", uid).Take(&c).Error
	return c, err
}

func lockRecovery(ctx context.Context, tx *gorm.DB, name string, digest []byte) (string, error) {
	var u core.User
	err := tx.WithContext(ctx).Table("users").Select("id").Where("name=? AND disabled=0 AND recovery_hash=?", name, digest).
		Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate}).Take(&u).Error
	return u.ID, err
}

func lockManagedUser(ctx context.Context, tx *gorm.DB, uid string) (core.User, error) {
	var u core.User
	err := tx.WithContext(ctx).Table("users").Select("id,is_admin,disabled").
		Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate}).Where("id=?", uid).Take(&u).Error
	return u, err
}

func expireAccountAccess(ctx context.Context, tx *gorm.DB, actor, uid string) error {
	if err := removeSessions(ctx, tx, uid, nil, ""); err != nil {
		return err
	}
	if err := invalidateUserMemberships(ctx, tx, uid); err != nil {
		return err
	}
	if err := revokeAccountShares(ctx, tx, actor, "(s.creator_id=? OR b.owner_id=?)", uid, uid); err != nil {
		return err
	}
	// 不保留指定分享旧凭据，恢复后仍须验证当前身份和文集权限。
	return tx.WithContext(ctx).Table("share_visits").Where("user_id=? AND expires_at>UTC_TIMESTAMP()", uid).Update("expires_at", gorm.Expr("UTC_TIMESTAMP()")).Error
}
