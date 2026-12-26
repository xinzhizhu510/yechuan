package team

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"yechuan/internal/core"
)

type accountPolicy struct {
	Registration     string `json:"registration" gorm:"column:registration"`
	AllowTeams       bool   `json:"allowTeams" gorm:"column:allow_teams"`
	DefaultCanCreate bool   `json:"defaultCanCreate" gorm:"column:default_can_create"`
	AllowExternal    bool   `json:"allowExternal" gorm:"column:allow_external"`
	Version          int    `json:"version" gorm:"column:version"`
}

func migrateAccounts(ctx context.Context, db *gorm.DB) error {
	for _, stmt := range []string{
		`CREATE TABLE IF NOT EXISTS account_policy (
 singleton TINYINT PRIMARY KEY,registration ENUM('open','invite','closed') NOT NULL DEFAULT 'open',
 allow_teams BOOLEAN NOT NULL DEFAULT TRUE,default_can_create BOOLEAN NOT NULL DEFAULT TRUE,
 allow_external BOOLEAN NOT NULL DEFAULT TRUE,version INT UNSIGNED NOT NULL DEFAULT 1
 ) ENGINE=InnoDB`,
		`INSERT INTO account_policy(singleton) VALUES(1) ON DUPLICATE KEY UPDATE singleton=1`,
	} {
		if err := db.WithContext(ctx).Exec(stmt).Error; err != nil {
			return err
		}
	}
	return accountsReady(ctx, db)
}

func accountsReady(ctx context.Context, db *gorm.DB) error {
	rows, err := db.WithContext(ctx).Raw(`SELECT u.nickname,u.avatar,u.personal_share,u.recovery_hash,u.must_change_password,u.disabled,
 s.id,s.device,s.started_at FROM users u,user_sessions s LIMIT 0`).Rows()
	if err != nil {
		return err
	}
	if err = rows.Close(); err != nil {
		return err
	}
	_, err = platformPolicy(ctx, db)
	return err
}

func platformPolicy(ctx context.Context, tx *gorm.DB) (accountPolicy, error) {
	var p accountPolicy
	err := tx.WithContext(ctx).Table("account_policy").
		Select("registration,allow_teams,default_can_create,allow_external,version").Where("singleton=1").Take(&p).Error
	return p, err
}

func lockingPlatformPolicy(ctx context.Context, tx *gorm.DB) (accountPolicy, error) {
	return platformPolicy(ctx, tx.WithContext(ctx).Clauses(clause.Locking{Strength: clause.LockingStrengthShare}))
}

func setInitialRegistration(ctx context.Context, tx *gorm.DB, registration string) error {
	return tx.WithContext(ctx).Table("account_policy").Where("singleton=1").Update("registration", registration).Error
}

func persistPolicy(ctx context.Context, tx *gorm.DB, p accountPolicy) error {
	query := tx.WithContext(ctx).Table("account_policy").Where("singleton=1 AND version=?", p.Version).
		Updates(map[string]any{"registration": p.Registration, "allow_external": p.AllowExternal, "allow_teams": p.AllowTeams, "default_can_create": p.DefaultCanCreate, "version": gorm.Expr("version+1")})
	if query.Error != nil {
		return query.Error
	}
	if query.RowsAffected != 1 {
		return core.Error(409, "policy_changed", "平台策略已修改，请重新加载后确认")
	}
	return nil
}

func countExternalShares(ctx context.Context, tx *gorm.DB) (int64, error) {
	var count int64
	err := tx.WithContext(ctx).Table("share_links").Where("mode<>'members' AND revoked=0").Count(&count).Error
	return count, err
}

// 收紧策略、停用身份或解散团队时永久停用相关链接。条件来自后端固定表达式，值单独绑定。
// 在同一事务中批量写入逐条审计，只记录对象 ID，不读取分享令牌。
func revokeAccountShares(ctx context.Context, tx *gorm.DB, actor, condition string, args ...any) error {
	type link struct {
		ID     string `gorm:"column:id"`
		BookID string `gorm:"column:book_id"`
	}
	for {
		var rows []link
		err := tx.WithContext(ctx).Table("share_links AS s").Select("s.id,s.book_id").
			Joins("JOIN books AS b ON b.id=s.book_id").Where("s.revoked=0").Where(condition, args...).
			Order("s.id").Limit(200).Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "s"}}).Find(&rows).Error
		if err != nil || len(rows) == 0 {
			return err
		}
		ids := make([]string, 0, len(rows))
		audits := make([]map[string]any, 0, len(rows))
		for _, item := range rows {
			ids = append(ids, item.ID)
			audits = append(audits, map[string]any{"user_id": actor, "action": "share.revoke", "book_id": item.BookID, "object_id": item.ID, "result": "success"})
		}
		if err = tx.WithContext(ctx).Table("share_links").Where("id IN ?", ids).Update("revoked", true).Error; err != nil {
			return err
		}
		if err = tx.WithContext(ctx).Table("audit_log").Create(&audits).Error; err != nil {
			return err
		}
		if len(rows) < 200 {
			return nil
		}
	}
}
