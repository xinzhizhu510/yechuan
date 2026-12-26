package team

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"yechuan/internal/core"
)

// 凭据仅用于创建账号和校验口令，列表和会话查询只返回公开用户字段。
type credential struct {
	User   core.User `gorm:"embedded"`
	Salt   []byte    `gorm:"column:salt" json:"-"`
	Hash   []byte    `gorm:"column:password_hash" json:"-"`
	Rounds int       `gorm:"column:iterations" json:"-"`
}

func (credential) TableName() string { return "users" }

type sessionRecord struct {
	Digest    []byte    `gorm:"column:digest;primaryKey" json:"-"`
	UserID    string    `gorm:"column:user_id"`
	ExpiresAt time.Time `gorm:"column:expires_at"`
}

func (sessionRecord) TableName() string { return "user_sessions" }

func readCredential(ctx context.Context, db *gorm.DB, name string) (credential, error) {
	var c credential
	err := db.WithContext(ctx).Select("id,disabled,salt,iterations,password_hash").
		Where("name = ?", name).Take(&c).Error
	return c, err
}

func verifiedLogin(ctx context.Context, tx *gorm.DB, uid string, hash []byte) (core.User, error) {
	var user core.User
	err := tx.WithContext(ctx).Table("users").Select("id,name,nickname,avatar,is_admin,can_create,must_change_password,personal_share").
		Where("id=? AND password_hash=? AND disabled=0", uid, hash).
		Clauses(clause.Locking{Strength: clause.LockingStrengthShare}).Take(&user).Error
	user.Avatar, _ = normalizeAvatar(user.Avatar)
	return user, err
}

func needsSetup(ctx context.Context, tx *gorm.DB) (bool, error) {
	var count int64
	err := tx.WithContext(ctx).Table("team_setup").Count(&count).Error
	return count == 0, err
}

func reserveSetup(ctx context.Context, tx *gorm.DB) error {
	return tx.WithContext(ctx).Table("team_setup").Create(map[string]any{"singleton": 1}).Error
}

func sessionUser(ctx context.Context, tx *gorm.DB, hash []byte, lock bool) (core.User, error) {
	var u core.User
	if hash == nil {
		return u, gorm.ErrRecordNotFound
	}
	query := tx.WithContext(ctx).Table("user_sessions AS s").
		Select("u.id,u.name,u.nickname,u.avatar,u.is_admin,u.can_create,u.personal_share,u.must_change_password").
		Joins("JOIN users AS u ON u.id = s.user_id").
		Where("s.digest = ? AND s.expires_at > UTC_TIMESTAMP() AND u.disabled=0", hash)
	if lock {
		query = query.Clauses(clause.Locking{Strength: clause.LockingStrengthShare})
	}
	err := query.Take(&u).Error
	u.Avatar, _ = normalizeAvatar(u.Avatar)
	return u, err
}

func replaceSession(ctx context.Context, tx *gorm.DB, previous, hash []byte, userID string) error {
	db := tx.WithContext(ctx)
	if err := db.Where("digest = ? OR expires_at <= UTC_TIMESTAMP()", previous).Delete(&sessionRecord{}).Error; err != nil {
		return err
	}
	// 使用数据库的 UTC 时钟签发和检查过期时间，避免应用和 MySQL 时区不同。
	device, _ := ctx.Value(deviceKey{}).(string)
	return db.Model(&sessionRecord{}).Create(map[string]any{
		"id": core.ID(), "device": device, "started_at": gorm.Expr("UTC_TIMESTAMP()"),
		"digest": hash, "user_id": userID,
		"expires_at": gorm.Expr("TIMESTAMPADD(SECOND, ?, UTC_TIMESTAMP())", sessionSeconds),
	}).Error
}

func lockSession(ctx context.Context, tx *gorm.DB, hash []byte) (string, error) {
	var s sessionRecord
	err := tx.WithContext(ctx).Select("user_id").
		Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate}).
		Where("digest = ? AND expires_at > UTC_TIMESTAMP()", hash).Take(&s).Error
	return s.UserID, err
}

func deleteSession(ctx context.Context, tx *gorm.DB, hash []byte) error {
	return tx.WithContext(ctx).Where("digest = ?", hash).Delete(&sessionRecord{}).Error
}
