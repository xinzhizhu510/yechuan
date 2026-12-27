package connector

import (
	"context"
	"errors"
	"slices"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"yechuan/internal/core"
)

type grantRecord struct {
	ID         string     `gorm:"column:id;primaryKey"`
	UserID     string     `gorm:"column:user_id"`
	TokenHash  []byte     `gorm:"column:token_hash" json:"-"`
	Settings   Connection `gorm:"column:settings;serializer:json"`
	Version    int        `gorm:"column:version"`
	Paused     bool       `gorm:"column:paused"`
	Verified   bool       `gorm:"column:verified"`
	ExpiresAt  time.Time  `gorm:"column:expires_at"`
	LastUsedAt *time.Time `gorm:"column:last_used_at"`
	RateMinute int64      `gorm:"column:rate_minute"`
	RateCalls  int        `gorm:"column:rate_calls"`
	RateWrites int        `gorm:"column:rate_writes"`
	Now        time.Time  `gorm:"column:grant_now;->"`
	Username   string     `gorm:"column:username;->"`
}

func (grantRecord) TableName() string { return "connector_grants" }

func (g grantRecord) value() Connection {
	c := g.Settings
	c.ID, c.Version = g.ID, g.Version
	c.ExpiresAt = g.ExpiresAt.UTC().Format(time.RFC3339)
	c.LastUsedAt = ""
	if g.LastUsedAt != nil {
		c.LastUsedAt = g.LastUsedAt.UTC().Format(time.RFC3339)
	}
	switch {
	case len(g.TokenHash) == 0:
		c.Status = "revoked"
	case !g.Now.Before(g.ExpiresAt):
		c.Status = "expired"
	case g.Paused:
		c.Status = "paused"
	case !g.Verified:
		c.Status = "pending"
	default:
		c.Status = "active"
	}
	if c.Rules == nil {
		c.Rules = []Rule{}
	}
	if c.Scopes == nil {
		c.Scopes = []Target{}
	}
	return c
}

func grantRows(ctx context.Context, tx *gorm.DB) *gorm.DB {
	return tx.WithContext(ctx).Table("connector_grants AS g").Select("g.*,UTC_TIMESTAMP(6) AS grant_now")
}
func personalGrants(ctx context.Context, tx *gorm.DB, uid string) ([]Connection, error) {
	var rows []grantRecord
	err := grantRows(ctx, tx).Where("g.user_id=? AND g.token_hash IS NOT NULL", uid).Order("g.id").Find(&rows).Error
	list := make([]Connection, 0, len(rows))
	for _, row := range rows {
		list = append(list, row.value())
	}
	return list, err
}
func adminGrants(ctx context.Context, tx *gorm.DB, scopeID, keyword string, page, size int) (grantPage, error) {
	var rows []grantRecord
	out := grantPage{Page: page, PageSize: size, Items: []grantSummary{}}
	q := tx.WithContext(ctx).Table("connector_grants AS g").
		Joins("JOIN users u ON g.user_id=u.id").Where("g.token_hash IS NOT NULL")
	if scopeID != "platform" {
		q = q.Where("JSON_CONTAINS(g.settings,JSON_OBJECT('spaceId', ?),'$.scopes')", scopeID)
	}
	if keyword != "" {
		q = q.Where("(LOCATE(LOWER(?),LOWER(u.name))>0 OR LOCATE(LOWER(?),LOWER(JSON_UNQUOTE(JSON_EXTRACT(g.settings,'$.name'))))>0)", keyword, keyword)
	}
	if err := q.Session(&gorm.Session{}).Count(&out.Total).Error; err != nil {
		return out, err
	}
	if int64((page-1)*size) >= out.Total {
		return out, nil
	}
	if err := q.Select("g.*,u.name AS username,UTC_TIMESTAMP(6) AS grant_now").Order("g.last_used_at DESC,g.id").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return out, err
	}
	for _, row := range rows {
		c := row.value()
		out.Items = append(out.Items, grantSummary{c.ID, c.Name, row.Username, c.Status, c.Version, c.Permissions, c.LastUsedAt})
	}
	return out, nil
}

func loadGrantRecord(ctx context.Context, tx *gorm.DB, uid, id string, hash []byte, lock bool) (grantRecord, error) {
	var row grantRecord
	q := grantRows(ctx, tx).Where("g.token_hash IS NOT NULL")
	if hash != nil {
		q = q.Where("g.token_hash=?", hash)
	} else {
		if !core.ValidID(id) {
			return row, grantDenied()
		}
		q = q.Where("g.id=?", id)
		if uid != "" {
			q = q.Where("g.user_id=?", uid)
		}
	}
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := q.Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if hash != nil {
			return row, grantUntrusted()
		}
		return row, grantDenied()
	}
	return row, err
}
func grantUser(ctx context.Context, tx *gorm.DB, uid string) (core.User, error) {
	var u core.User
	err := tx.WithContext(ctx).Table("users").Select("id,name,nickname,is_admin,can_create,personal_share").
		Where("id=? AND disabled=0 AND must_change_password=0", uid).Clauses(clause.Locking{Strength: "SHARE"}).Take(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return u, grantUntrusted()
	}
	return u, err
}

// 同账号的连接数检查、模板删除与配置修改共用单独的行锁，不把用户会话的共享锁升级为排他锁。
func lockGrantOwner(ctx context.Context, tx *gorm.DB, uid string) error {
	return tx.WithContext(ctx).Exec("INSERT INTO connector_limits(user_id) VALUES (?) ON DUPLICATE KEY UPDATE user_id=user_id", uid).Error
}
func grantClock(ctx context.Context, tx *gorm.DB) (time.Time, error) {
	var now time.Time
	err := tx.WithContext(ctx).Raw("SELECT UTC_TIMESTAMP(6)").Scan(&now).Error
	return now, err
}
func writeGrant(ctx context.Context, tx *gorm.DB, u core.User, row grantRecord, action string) error {
	if row.Version == 1 {
		if err := tx.WithContext(ctx).Create(&row).Error; err != nil {
			return err
		}
	} else {
		// 明确包含空令牌、false 和 NULL，确保撤权和轮换在同一事务内生效。
		result := tx.WithContext(ctx).Model(&grantRecord{}).Where("id=? AND version=?", row.ID, row.Version-1).
			Select("Settings", "Version", "TokenHash", "Paused", "Verified", "ExpiresAt", "LastUsedAt").Updates(&row)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return grantConflict()
		}
	}
	if row.Version > 1 {
		if action == "teamRevoke" {
			if err := carryGrantRequests(ctx, tx, row, core.SpaceID(ctx, u.ID)); err != nil {
				return err
			}
		}
		if err := expireGrantRequests(ctx, tx, row); err != nil {
			return err
		}
	}
	return core.Audit(ctx, tx, u.ID, "connector."+action, "", row.ID)
}
func touchGrant(ctx context.Context, tx *gorm.DB, row grantRecord) error {
	return tx.WithContext(ctx).Model(&grantRecord{}).Where("id=?", row.ID).
		Updates(map[string]any{"verified": row.Verified, "last_used_at": row.Now, "rate_minute": row.RateMinute, "rate_calls": row.RateCalls, "rate_writes": row.RateWrites}).Error
}

type grantPolicyRecord struct {
	ScopeID  string `gorm:"column:scope_id;primaryKey"`
	Settings Policy `gorm:"column:settings;serializer:json"`
	Version  int    `gorm:"column:version"`
}

func (grantPolicyRecord) TableName() string { return "connector_policy" }

func readGrantPolicy(ctx context.Context, tx *gorm.DB, scopeID, lock string) (Policy, error) {
	var row grantPolicyRecord
	q := tx.WithContext(ctx).Where("scope_id=?", scopeID)
	if lock != "" {
		q = q.Clauses(clause.Locking{Strength: lock})
	}
	err := q.Take(&row).Error
	if scopeID != "platform" && errors.Is(err, gorm.ErrRecordNotFound) {
		return initialGrantPolicy(), nil
	}
	p := row.Settings
	p.Version = row.Version
	return p, err
}
func PlatformPolicy(ctx context.Context, tx *gorm.DB) (Policy, error) {
	return readGrantPolicy(ctx, tx, "platform", "")
}
func writeGrantPolicy(ctx context.Context, tx *gorm.DB, uid, scopeID string, p Policy) error {
	current, err := readGrantPolicy(ctx, tx, scopeID, "UPDATE")
	if err != nil {
		return err
	}
	if current.Version != p.Version {
		return grantConflict()
	}
	row := grantPolicyRecord{scopeID, p, p.Version + 1}
	if current.Version == 0 {
		err = tx.WithContext(ctx).Create(&row).Error
	} else {
		err = tx.WithContext(ctx).Model(&grantPolicyRecord{}).Where("scope_id=?", scopeID).Select("Settings", "Version").Updates(&row).Error
	}
	if err != nil {
		return err
	}
	return core.Audit(ctx, tx, uid, "connector.policy", "", scopeID)
}
func teamGrantRole(ctx context.Context, tx *gorm.DB, uid, space string, lock bool) (string, error) {
	var result struct {
		Role string `gorm:"column:role"`
	}
	q := tx.WithContext(ctx).Table("space_members AS m").Select("m.role").Joins("JOIN spaces AS s ON m.space_id=s.id AND s.status='active'").
		Where("m.user_id=? AND m.space_id=? AND m.status='active'", uid, space)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "SHARE"})
	}
	err := q.Take(&result).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", grantDenied()
	}
	return result.Role, err
}

type grantTemplateRecord struct {
	ID       string   `gorm:"column:id;primaryKey"`
	UserID   string   `gorm:"column:user_id"`
	Settings Template `gorm:"column:settings;serializer:json"`
}

func (grantTemplateRecord) TableName() string { return "connector_templates" }
func Templates(ctx context.Context, tx *gorm.DB, uid string) ([]Template, error) {
	var rows []grantTemplateRecord
	if err := tx.WithContext(ctx).Where("user_id=?", uid).Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := slices.Clone(builtinGrantTemplates)
	for _, row := range rows {
		out = append(out, row.Settings)
	}
	return out, nil
}
func writeGrantTemplate(ctx context.Context, tx *gorm.DB, uid, action string, t Template) error {
	var err error
	q := tx.WithContext(ctx)
	switch {
	case action == "deleteTemplate":
		err = q.Where("user_id=? AND id=?", uid, t.ID).Delete(&grantTemplateRecord{}).Error
	case t.ID == "":
		t.ID = core.ID()
		err = q.Create(&grantTemplateRecord{t.ID, uid, t}).Error
	default:
		err = q.Model(&grantTemplateRecord{}).Where("user_id=? AND id=?", uid, t.ID).Select("Settings").Updates(&grantTemplateRecord{Settings: t}).Error
	}
	if err != nil {
		return err
	}
	return core.Audit(ctx, tx, uid, "connector."+action, "", t.ID)
}
func grantArchived(ctx context.Context, tx *gorm.DB, bookID string) (bool, error) {
	var row struct {
		Archived bool `gorm:"column:archived"`
	}
	err := tx.WithContext(ctx).Table("books").Select("archived").Where("id=?", bookID).Take(&row).Error
	return row.Archived, err
}
