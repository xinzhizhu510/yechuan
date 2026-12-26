package aiadmin

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"yechuan/internal/core"
)

// 平台单例作为策略修改与调用预留的共同锁。涉及团队、文集时先按工作区既有次序锁定。
func loadPolicy(ctx context.Context, tx *gorm.DB, write bool) (policyView, error) {
	var p policyView
	q := tx.WithContext(ctx).Table("ai_policy").Where("singleton=1")
	if write {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := q.Take(&p).Error
	return p, err
}

func savePolicy(ctx context.Context, tx *gorm.DB, p policyView) error {
	return tx.WithContext(ctx).Table("ai_policy").Where("singleton=1").Select("*").Updates(&p).Error
}

type settings struct {
	SpaceID      string `gorm:"column:space_id;primaryKey"`
	Enabled      bool   `gorm:"column:enabled"`
	Endpoint     string `gorm:"column:endpoint"`
	Model        string `gorm:"column:model"`
	SealedKey    []byte `gorm:"column:sealed_key" json:"-"`
	DailyLimit   int    `gorm:"column:daily_limit"`
	MonthlyLimit int    `gorm:"column:monthly_limit"`
	Version      uint32 `gorm:"column:version"`
}

func (settings) TableName() string { return "ai_settings" }

func loadSettings(ctx context.Context, tx *gorm.DB, space string) (settings, error) {
	s := settings{SpaceID: space}
	err := tx.WithContext(ctx).Where("space_id=?", space).Take(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = nil
	}
	return s, err
}

func saveSettings(ctx context.Context, tx *gorm.DB, s settings) error {
	return tx.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&s).Error
}

type restriction struct {
	SpaceID  string `gorm:"column:space_id;primaryKey"`
	Kind     string `gorm:"column:kind;primaryKey"`
	TargetID string `gorm:"column:target_id;primaryKey"`
	Enabled  bool   `gorm:"column:enabled"`
	Version  uint32 `gorm:"column:version"`
}

func (restriction) TableName() string { return "ai_restrictions" }

func loadRestriction(ctx context.Context, tx *gorm.DB, space, kind, target string) (restriction, error) {
	r := restriction{SpaceID: space, Kind: kind, TargetID: target, Enabled: true}
	err := tx.WithContext(ctx).Where("space_id=? AND kind=? AND target_id=?", space, kind, target).Take(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = nil
	}
	return r, err
}

func saveRestriction(ctx context.Context, tx *gorm.DB, r restriction) error {
	return tx.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&r).Error
}

// 空间管理接口不借用文集权限。与团队治理共用 spaces 锁，防止所有权移交期间沿用旧角色。
func spaceRole(ctx context.Context, tx *gorm.DB, uid string, write bool) (string, error) {
	id := core.SpaceID(ctx, uid)
	if id == uid {
		return "owner", nil
	}
	if write {
		var locked struct {
			ID string `gorm:"column:id"`
		}
		err := tx.WithContext(ctx).Table("spaces").Select("id").Where("id=? AND status='active'", id).
			Clauses(clause.Locking{Strength: "UPDATE"}).Take(&locked).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", core.Error(404, "space_not_found", "团队不存在或不可用")
		}
		if err != nil {
			return "", err
		}
	}
	// 必须等到取得团队锁后再查角色，不能在多表连接中先读到交接前的成员记录。
	var member struct {
		Role string `gorm:"column:role"`
	}
	q := tx.WithContext(ctx).Table("spaces s").Select("m.role").
		Joins("JOIN space_members m ON m.space_id=s.id AND m.user_id=? AND m.status='active'", uid).
		Where("s.id=? AND s.status='active'", id)
	err := q.Take(&member).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", core.Error(404, "space_not_found", "团队不存在或不可用")
	}
	return member.Role, err
}

func requireMember(ctx context.Context, tx *gorm.DB, space, uid string) error {
	var n int64
	if err := tx.WithContext(ctx).Table("space_members m").Joins("JOIN users u ON u.id=m.user_id AND u.disabled=0").
		Where("m.space_id=? AND m.user_id=? AND m.status='active'", space, uid).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return core.Error(404, "member_not_found", "未找到有效的团队成员")
	}
	return nil
}

func audit(ctx context.Context, tx *gorm.DB, uid, action, book, target string) error {
	space := core.SpaceID(ctx, uid)
	if space != uid && book == "" {
		if err := tx.WithContext(ctx).Table("space_audit").Create(map[string]any{
			"id": core.ID(), "space_id": space, "actor_id": uid, "action": action, "target_id": target, "created_at": gorm.Expr("UTC_TIMESTAMP(6)"),
		}).Error; err != nil {
			return err
		}
	}
	return core.Audit(ctx, tx, uid, action, book, target)
}
