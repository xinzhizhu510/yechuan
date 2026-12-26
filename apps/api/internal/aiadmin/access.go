package aiadmin

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/url"

	"gorm.io/gorm"

	"yechuan/internal/core"
)

type rules struct {
	platform policyView
	space    settings
	member   restriction
	book     restriction
}

// 调用方先校验文集角色和文档状态。本包只复核额外的 AI 授权。
func loadRules(ctx context.Context, tx *gorm.DB, uid, bookID string, write bool) (rules, error) {
	var r rules
	var err error
	r.platform, err = loadPolicy(ctx, tx, write)
	if err != nil {
		return r, err
	}
	id := core.SpaceID(ctx, uid)
	r.space, err = loadSettings(ctx, tx, id)
	if err != nil {
		return r, err
	}
	r.member, err = loadRestriction(ctx, tx, id, "member", uid)
	if err != nil {
		return r, err
	}
	if bookID != "" {
		r.book, err = loadRestriction(ctx, tx, id, "book", bookID)
	}
	return r, err
}

func (r rules) disabled(test bool) string {
	switch {
	case !r.platform.Enabled:
		return "ai_disabled"
	case !test && !r.space.Enabled:
		return "ai_space_disabled"
	case !r.member.Enabled:
		return "ai_member_disabled"
	case !test && !r.book.Enabled:
		return "ai_book_disabled"
	}
	return ""
}

func (r rules) revision() string {
	binding := fmt.Sprintf("%s/%s/%s/%d/%d/%d/%d", r.space.SpaceID, r.member.TargetID, r.book.TargetID,
		r.platform.Version, r.space.Version, r.member.Version, r.book.Version)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(binding)))
}

func host(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil {
		return ""
	}
	return u.Host
}

func (r rules) check(revision string, test bool) error {
	if reason := r.disabled(test); reason != "" {
		return core.Error(403, reason, "当前策略不允许使用 AI 写作")
	}
	if !test && r.revision() != revision {
		return changedPolicy()
	}
	return nil
}

func Status(ctx context.Context, tx *gorm.DB, uid, bookID string) (Available, error) {
	r, err := loadRules(ctx, tx, uid, bookID, false)
	if err != nil {
		return Available{}, err
	}
	if reason := r.disabled(false); reason != "" {
		return Available{Reason: reason}, nil
	}
	if _, err := r.space.config(); err != nil {
		return Available{Reason: "ai_key_unavailable"}, nil
	}
	return Available{Enabled: true, Model: r.space.Model, Host: host(r.space.Endpoint), Revision: r.revision()}, nil
}

// Check 用在生成结束和采纳的写事务中，锁的生命周期覆盖后续文档写入。
func Check(ctx context.Context, tx *gorm.DB, uid, bookID, revision string) error {
	r, err := loadRules(ctx, tx, uid, bookID, true)
	if err != nil {
		return err
	}
	return r.check(revision, false)
}

// AllowReference 只能在同空间来源文集读取授权通过后调用。来源不能借目标文集的开关放行。
func AllowReference(ctx context.Context, tx *gorm.DB, uid, sourceBookID string) error {
	r, err := loadRestriction(ctx, tx, core.SpaceID(ctx, uid), "book", sourceBookID)
	if err != nil {
		return err
	}
	if !r.Enabled {
		return core.Error(403, "ai_reference_disabled", "来源文集已禁止使用 AI")
	}
	return nil
}
