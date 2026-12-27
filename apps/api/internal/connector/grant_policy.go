package connector

import (
	"context"
	"slices"

	"gorm.io/gorm"
	"yechuan/internal/core"
)

var grantPermissions = []string{"search", "read", "create", "append", "upload", "update", "folder", "submit", "publish"}

func initialGrantPolicy() Policy {
	return Policy{Personal: true, Teams: true, MaxConnections: 10, MaxDays: 90, Rate: 60, WriteRate: 10, RetentionDays: 90, Permissions: slices.Clone(grantPermissions), Users: []string{}, Books: []string{}}
}
func validGrantValues(values []string, valid func(string) bool) bool {
	seen := map[string]bool{}
	for _, v := range values {
		if seen[v] || !valid(v) {
			return false
		}
		seen[v] = true
	}
	return true
}
func grantPermissionSet(values []string) bool {
	return len(values) > 0 && len(values) <= len(grantPermissions) && validGrantValues(values, func(v string) bool { return slices.Contains(grantPermissions, v) })
}

func validateGrantPolicy(p Policy, platform bool) error {
	if !grantPermissionSet(p.Permissions) {
		return grantInvalid("请至少选择一项有效操作")
	}
	if len(p.Users) > 1000 || len(p.Books) > 1000 || !validGrantValues(p.Users, core.ValidID) || !validGrantValues(p.Books, core.ValidID) {
		return grantInvalid("成员和文集限制含无效、重复或过多的标识")
	}
	if platform {
		if len(p.Users) > 0 || len(p.Books) > 0 {
			return grantInvalid("成员和文集限制请在团队策略设置")
		}
		if p.MaxConnections < 1 || p.MaxConnections > 100 || p.MaxDays < 1 || p.MaxDays > 365 || p.Rate < 1 || p.Rate > 6000 || p.WriteRate < 1 || p.WriteRate > p.Rate || p.RetentionDays < 1 || p.RetentionDays > 3650 {
			return grantInvalid("请检查连接数、有效期、调用频率与记录保留天数")
		}
	}
	return nil
}

func grantManagerScope(ctx context.Context, tx *gorm.DB, u core.User, level string, save, lock bool) (string, error) {
	if level == "platform" && u.Admin {
		return "platform", nil
	}
	space := core.SpaceID(ctx, u.ID)
	if level != "team" || space == u.ID || !core.ValidID(space) {
		return "", grantDenied()
	}
	role, err := teamGrantRole(ctx, tx, u.ID, space, lock)
	if err != nil {
		return "", err
	}
	if role != "owner" && (save || role != "admin") {
		return "", grantDenied()
	}
	return space, nil
}
func RequireManager(ctx context.Context, tx *gorm.DB, u core.User, level string) error {
	_, err := grantManagerScope(ctx, tx, u, level, false, false)
	return err
}

func grantAdminOverview(ctx context.Context, tx *gorm.DB, u core.User, level string) (grantAdminView, error) {
	scopeID, err := grantManagerScope(ctx, tx, u, level, false, false)
	if err != nil {
		return grantAdminView{}, err
	}
	p, err := readGrantPolicy(ctx, tx, scopeID, "")
	if err != nil {
		return grantAdminView{}, err
	}
	grants, err := adminGrants(ctx, tx, scopeID, "", 1, 20)
	return grantAdminView{p, grants.Items, grants.Total}, err
}

func changeGrantPolicy(ctx context.Context, tx *gorm.DB, u core.User, level string, in grantAdminInput) error {
	scopeID, err := grantManagerScope(ctx, tx, u, level, in.Action == "save", true)
	if err != nil {
		return err
	}
	switch in.Action {
	case "save":
		p := in.Policy
		if err := validateGrantPolicy(p, scopeID == "platform"); err != nil {
			return err
		}
		if scopeID != "platform" {
			if err := grantTeamTargets(ctx, tx, scopeID, p); err != nil {
				return err
			}
			// 各项配额仅由平台管理。团队策略只设置本团队的权限上限。
			restricted := initialGrantPolicy()
			restricted.Version, restricted.Enabled, restricted.Permissions, restricted.Users, restricted.Books = p.Version, p.Enabled, p.Permissions, p.Users, p.Books
			p = restricted
		}
		if p.Users == nil {
			p.Users = []string{}
		}
		if p.Books == nil {
			p.Books = []string{}
		}
		if err := writeGrantPolicy(ctx, tx, u.ID, scopeID, p); err != nil {
			return err
		}
		return grantSpaceAudit(ctx, tx, scopeID, u, "connector.policy", scopeID)
	case "revoke":
		row, err := loadGrantRecord(ctx, tx, "", in.ID, nil, true)
		if err != nil {
			return err
		}
		if scopeID == "platform" {
			row.TokenHash = nil
		} else {
			// 保留失效位置的标识供用户修正映射，绝不回退到连接默认位置。
			before := len(row.Settings.Scopes)
			row.Settings.Scopes = slices.DeleteFunc(row.Settings.Scopes, func(t Target) bool { return t.SpaceID == scopeID })
			if len(row.Settings.Scopes) == before {
				return grantDenied()
			}
			if len(row.Settings.Scopes) == 0 {
				row.Paused = true
			}
		}
		if row.Version != in.Version {
			return grantConflict()
		}
		row.Version++
		if err := writeGrant(ctx, tx, u, row, level+"Revoke"); err != nil {
			return err
		}
		return grantSpaceAudit(ctx, tx, scopeID, u, "connector.revoke", row.ID)
	default:
		return grantInvalid("未知的管理操作")
	}
}
