package aiadmin

import (
	"context"

	"gorm.io/gorm"

	"yechuan/internal/core"
	"yechuan/internal/team"
)

func forbidden() error {
	return core.Error(403, "ai_forbidden", "没有管理此项 AI 设置或查看用量的权限")
}

func changedPolicy() error {
	return core.Error(409, "ai_policy_changed", "AI 设置已变更，请刷新后重新确认")
}

func validateEdit(version *uint32, enabled *bool, current uint32) error {
	if version == nil || enabled == nil {
		return core.Error(400, "invalid_ai_settings", "请提供当前版本和开关状态")
	}
	if *version != current {
		return changedPolicy()
	}
	return nil
}

func validateLimits(daily, monthly *int) error {
	for _, n := range []*int{daily, monthly} {
		if n != nil && (*n < 0 || *n > 100_000_000) {
			return core.Error(400, "invalid_ai_quota", "调用额度应为 0 至 1 亿次，0 表示不限制")
		}
	}
	return nil
}

func platformSettings(ctx context.Context, tx *gorm.DB, u core.User, in *policyInput) (policyView, error) {
	if !u.Admin {
		return policyView{}, forbidden()
	}
	p, err := loadPolicy(ctx, tx, in != nil)
	if err != nil || in == nil {
		return p, err
	}
	if err := validateEdit(in.Version, in.Enabled, p.Version); err != nil {
		return p, err
	}
	if err := validateLimits(in.DailyLimit, in.MonthlyLimit); err != nil {
		return p, err
	}
	if in.DailyLimit != nil {
		p.DailyLimit = *in.DailyLimit
	}
	if in.MonthlyLimit != nil {
		p.MonthlyLimit = *in.MonthlyLimit
	}
	if in.Concurrency != nil {
		p.Concurrency = *in.Concurrency
	}
	if p.Concurrency < 1 || p.Concurrency > 1000 {
		return p, core.Error(400, "invalid_ai_concurrency", "全站并发数应为 1 至 1000")
	}
	p.Version++
	p.Enabled = *in.Enabled
	if err := savePolicy(ctx, tx, p); err != nil {
		return p, err
	}
	return p, core.Audit(ctx, tx, u.ID, "ai.policy", "", "")
}

func requireOwner(ctx context.Context, tx *gorm.DB, uid string, write bool) error {
	role, err := spaceRole(ctx, tx, uid, write)
	if err != nil {
		return err
	}
	if role != "owner" {
		return forbidden()
	}
	return nil
}

func spaceSettings(ctx context.Context, tx *gorm.DB, uid string, in *settingsInput) (settingsView, error) {
	var result settingsView
	if err := requireOwner(ctx, tx, uid, in != nil); err != nil {
		return result, err
	}
	p, err := loadPolicy(ctx, tx, in != nil)
	if err != nil {
		return result, err
	}
	s, err := loadSettings(ctx, tx, core.SpaceID(ctx, uid))
	if err != nil {
		return result, err
	}
	if in != nil {
		s, err = s.changed(*in)
		if err != nil {
			return result, err
		}
		if err := saveSettings(ctx, tx, s); err != nil {
			return result, err
		}
		if err := audit(ctx, tx, uid, "ai.settings", "", s.SpaceID); err != nil {
			return result, err
		}
	}
	return settingsView{SpaceID: s.SpaceID, Enabled: s.Enabled, Endpoint: s.Endpoint, Model: s.Model,
		KeyConfigured: len(s.SealedKey) > 0, DailyLimit: s.DailyLimit, MonthlyLimit: s.MonthlyLimit,
		Version: s.Version, PlatformEnabled: p.Enabled}, nil
}

func manageRestriction(ctx context.Context, tx *gorm.DB, uid, kind, target string, in *restrictionInput) (restrictionView, error) {
	var result restrictionView
	var book string
	space := core.SpaceID(ctx, uid)
	switch kind {
	case "member":
		if space == uid {
			return result, forbidden()
		}
		if err := requireOwner(ctx, tx, uid, in != nil); err != nil {
			return result, err
		}
		if err := requireMember(ctx, tx, space, target); err != nil {
			return result, err
		}
	case "book":
		role, _, err := team.Access(ctx, tx, uid, target, in != nil)
		if err != nil {
			return result, err
		}
		if role != "owner" {
			return result, forbidden()
		}
		book = target
	default:
		return result, forbidden()
	}
	if in != nil {
		if _, err := loadPolicy(ctx, tx, true); err != nil {
			return result, err
		}
	}
	r, err := loadRestriction(ctx, tx, space, kind, target)
	if err != nil {
		return result, err
	}
	if in != nil {
		if err := validateEdit(in.Version, in.Enabled, r.Version); err != nil {
			return result, err
		}
		r.Version++
		r.Enabled = *in.Enabled
		if err := saveRestriction(ctx, tx, r); err != nil {
			return result, err
		}
		if err := audit(ctx, tx, uid, "ai."+kind, book, target); err != nil {
			return result, err
		}
	}
	return restrictionView{Enabled: r.Enabled, Version: r.Version}, nil
}
