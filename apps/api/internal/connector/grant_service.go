package connector

import (
	"context"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"gorm.io/gorm"
	"yechuan/internal/core"
)

func grantsForUser(ctx context.Context, tx *gorm.DB, u core.User) (grantOverview, error) {
	var out grantOverview
	var err error
	if out.Policy, err = PlatformPolicy(ctx, tx); err != nil {
		return out, err
	}
	if out.Connections, err = personalGrants(ctx, tx, u.ID); err != nil {
		return out, err
	}
	if out.Locations, err = Locations(ctx, tx, u); err != nil {
		return out, err
	}
	out.Templates, err = Templates(ctx, tx, u.ID)
	return out, err
}

func grantLabel(name string) bool {
	return name != "" && utf8.RuneCountInString(name) <= 64 && strings.IndexFunc(name, unicode.IsControl) < 0 && !strings.Contains(name, grantPrefix)
}
func grantCovers(scope Target, l Location) bool {
	return scope.SpaceID == l.SpaceID && scope.BookID == l.BookID && (scope.ParentID == "" || scope.ParentID == l.ParentID || slices.Contains(l.Ancestors, scope.ParentID))
}

func validateGrant(c *Connection, locations []Location, templates []Template) error {
	c.Name = strings.TrimSpace(c.Name)
	c.Client = strings.TrimSpace(c.Client)
	if c.Client == "" {
		c.Client = "Codex"
	}
	if !strings.EqualFold(c.Client, "Codex") || !grantLabel(c.Name) {
		return grantInvalid("请检查客户端和连接名称")
	}
	if len(c.Scopes) == 0 || len(c.Scopes) > 200 || !grantPermissionSet(c.Permissions) {
		return grantInvalid("请选择授权范围和允许的操作")
	}
	byTarget := make(map[Target]Location, len(locations))
	for _, l := range locations {
		byTarget[l.Target] = l
	}
	seen := make(map[Target]bool)
	for _, s := range c.Scopes {
		l, ok := byTarget[s]
		if !ok || seen[s] || len(grantIntersection(c.Permissions, l.Permissions, false)) == 0 {
			return grantInvalid("授权范围不可用、重复或操作受限，请检查最新权限")
		}
		seen[s] = true
	}
	// 防止先取得受限连接、再因角色提升意外启用此前从未允许的能力。
	for _, p := range c.Permissions {
		if !slices.ContainsFunc(c.Scopes, func(s Target) bool { return slices.Contains(byTarget[s].Permissions, p) }) {
			return grantInvalid("存在当前授权范围不能使用的操作")
		}
	}
	if c.TemplateID == "" {
		c.TemplateID = "issue"
	}
	if !templatePresent(templates, c.TemplateID) {
		return grantInvalid("所选模板不可用")
	}
	if !slices.Contains(c.Permissions, "create") {
		c.Destination = Target{}
		c.Rules = []Rule{}
		return nil
	}
	writable := func(t Target) bool {
		l, ok := byTarget[t]
		return ok && slices.Contains(l.Permissions, "create") && slices.ContainsFunc(c.Scopes, func(s Target) bool { return grantCovers(s, l) })
	}
	if !writable(c.Destination) {
		return grantInvalid("请选择已授权范围内可写的默认位置")
	}
	if len(c.Rules) > 100 {
		return grantInvalid("项目映射最多 100 条")
	}
	for i := range c.Rules {
		r := &c.Rules[i]
		r.Project = strings.TrimSpace(r.Project)
		if !grantLabel(r.Project) || slices.ContainsFunc(c.Rules[:i], func(old Rule) bool { return strings.EqualFold(old.Project, r.Project) }) {
			return grantInvalid("请填写不重复的项目标识")
		}
		if !writable(r.Target) || r.TemplateID != "" && !templatePresent(templates, r.TemplateID) {
			return grantInvalid("项目映射中包含无效的写入位置或模板")
		}
	}
	return nil
}

func prepareGrant(ctx context.Context, tx *gorm.DB, u core.User, c Connection) (Connection, error) {
	// 对客户端的响应派生字段一律丢弃，避免身份、日期和状态被请求体覆盖。
	c.ID, c.Status, c.ExpiresAt, c.LastUsedAt, c.Version = "", "", "", "", 0
	locations, err := locationsForGrant(ctx, tx, u, true, nil)
	if err != nil {
		return Connection{}, err
	}
	templates, err := Templates(ctx, tx, u.ID)
	if err != nil {
		return Connection{}, err
	}
	if err = validateGrant(&c, locations, templates); err != nil {
		return Connection{}, err
	}
	return c, nil
}

func changeGrant(ctx context.Context, tx *gorm.DB, u core.User, in grantInput) (grantResult, error) {
	var out grantResult
	if err := lockGrantOwner(ctx, tx, u.ID); err != nil {
		return out, err
	}
	if in.Action == "saveTemplate" || in.Action == "deleteTemplate" {
		return out, changeGrantTemplate(ctx, tx, u.ID, in)
	}
	p, err := readGrantPolicy(ctx, tx, "platform", "SHARE")
	if err != nil {
		return out, err
	}
	if !p.Enabled && !p.OpenAPI && in.Action != "revoke" && in.Action != "pause" {
		return out, grantDenied()
	}
	var row grantRecord
	if in.Action != "create" {
		row, err = loadGrantRecord(ctx, tx, u.ID, in.Connection.ID, nil, true)
		if err != nil {
			return out, err
		}
		if row.Version != in.Connection.Version {
			return out, grantConflict()
		}
	}
	switch in.Action {
	case "create", "update":
		settings, err := prepareGrant(ctx, tx, u, in.Connection)
		if err != nil {
			return out, err
		}
		existing, err := personalGrants(ctx, tx, u.ID)
		if err != nil {
			return out, err
		}
		if in.Action == "create" {
			if len(existing) >= p.MaxConnections {
				return out, grantInvalid("连接数量已达上限，请先撤销不再使用的连接")
			}
			row.ID, row.UserID = core.ID(), u.ID
			row.Now, err = grantClock(ctx, tx)
			if err != nil {
				return out, err
			}
		}
		if slices.ContainsFunc(existing, func(c Connection) bool { return c.ID != row.ID && strings.EqualFold(c.Name, settings.Name) }) {
			return out, grantInvalid("连接名称已存在，请使用不同的设备名称")
		}
		row.Settings = settings
	case "pause":
		if row.Paused {
			return out, grantConflict()
		}
		row.Paused = true
	case "revoke":
		row.TokenHash = nil
	case "resume", "rotate":
		if in.Action == "resume" && (!row.Paused || !row.Now.Before(row.ExpiresAt)) {
			return out, grantConflict()
		}
		if in.Action == "rotate" && row.Paused && row.Now.Before(row.ExpiresAt) {
			return out, grantInvalid("连接已停用，请先恢复")
		}
		// 重新启用必须检查旧范围和规则，不能悄然恢复已移除的团队授权。
		row.Settings, err = prepareGrant(ctx, tx, u, row.Settings)
		if err != nil {
			return out, err
		}
		row.Paused = false
	default:
		return out, grantInvalid("未知的连接操作")
	}
	if in.Action == "create" || in.Action == "rotate" {
		if in.Days < 1 || in.Days > p.MaxDays {
			return out, grantInvalid("有效期超出当前平台允许的范围")
		}
		out.Token, row.TokenHash = newGrantToken()
		row.Verified, row.LastUsedAt = false, nil
		row.ExpiresAt = row.Now.AddDate(0, 0, in.Days)
	}
	row.Version++
	if err = writeGrant(ctx, tx, u, row, in.Action); err != nil {
		return grantResult{}, err
	}
	c := row.value()
	out.Connection = &c
	return out, nil
}
