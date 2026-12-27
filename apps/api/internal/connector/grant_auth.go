package connector

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"
	"yechuan/internal/core"
	"yechuan/internal/team"
)

const grantPrefix = "yc_mcp_"

func newGrantToken() (string, []byte) {
	var b [32]byte
	rand.Read(b[:])
	token := grantPrefix + hex.EncodeToString(b[:])
	return token, grantDigest(token)
}

func grantDigest(token string) []byte {
	if !strings.HasPrefix(token, grantPrefix) || len(token) != len(grantPrefix)+64 {
		return nil
	}
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}

func (g *grantRecord) consume(p Policy, write bool) error {
	minute := g.Now.Unix() / 60
	if g.RateMinute != minute {
		g.RateMinute, g.RateCalls, g.RateWrites = minute, 0, 0
	}
	if g.RateCalls >= p.Rate || write && g.RateWrites >= p.WriteRate {
		return core.Error(429, "connector_rate_limit", "该连接调用过于频繁，请稍后重试")
	}
	g.RateCalls++
	if write {
		g.RateWrites++
	}
	return nil
}

// Verify 在工具所属事务中验证独立令牌。只读工具同样需要串行更新调用额度。
// 标记验证只发生在约定的客户端上下文读取，不把工具发现当作验证成功。
func Verify(ctx context.Context, tx *gorm.DB, token string, openAPI, write, markVerified bool) (core.User, Connection, error) {
	var empty core.User
	hash := grantDigest(token)
	if hash == nil {
		return empty, Connection{}, grantUntrusted()
	}
	p, err := readGrantPolicy(ctx, tx, "platform", "SHARE")
	if err != nil {
		return empty, Connection{}, err
	}
	if openAPI && !p.OpenAPI || !openAPI && !p.Enabled {
		return empty, Connection{}, core.Error(403, "connector_disabled", "平台未启用此接入方式")
	}
	g, err := loadGrantRecord(ctx, tx, "", "", hash, true)
	if err != nil {
		return empty, Connection{}, err
	}
	if !g.available() {
		return empty, Connection{}, grantUntrusted()
	}
	u, err := grantUser(ctx, tx, g.UserID)
	if err != nil {
		return empty, Connection{}, err
	}
	if err = g.consume(p, write); err != nil {
		return empty, Connection{}, err
	}
	g.Verified = g.Verified || markVerified
	if err = touchGrant(ctx, tx, g); err != nil {
		return empty, Connection{}, err
	}
	c := g.value()
	c.locked = true
	c.LastUsedAt = g.Now.UTC().Format(time.RFC3339)
	return u, c, nil
}

func (g grantRecord) available() bool {
	return !g.Paused && len(g.TokenHash) == sha256.Size && g.Now.Before(g.ExpiresAt)
}

func authorizedGrant(ctx context.Context, tx *gorm.DB, uid, id string, lock bool) (Connection, error) {
	if !core.ValidID(uid) {
		return Connection{}, grantDenied()
	}
	strength := ""
	if lock {
		strength = "SHARE"
	}
	p, err := readGrantPolicy(ctx, tx, "platform", strength)
	if err != nil {
		return Connection{}, err
	}
	if !p.Enabled && !p.OpenAPI {
		return Connection{}, grantDenied()
	}
	g, err := loadGrantRecord(ctx, tx, uid, id, nil, lock)
	if err != nil {
		return Connection{}, err
	}
	if !g.available() {
		return Connection{}, grantDenied()
	}
	c := g.value()
	c.locked = lock
	return c, nil
}
func LoadGrant(ctx context.Context, tx *gorm.DB, uid, id string) (Connection, error) {
	return authorizedGrant(ctx, tx, uid, id, true)
}
func ReadGrant(ctx context.Context, tx *gorm.DB, uid, id string) (Connection, error) {
	return authorizedGrant(ctx, tx, uid, id, false)
}

func (p Policy) permits(uid, bookID string) bool {
	return (len(p.Users) == 0 || slices.Contains(p.Users, uid)) && (len(p.Books) == 0 || slices.Contains(p.Books, bookID))
}

func grantIntersection(selected, allowed []string, readOnly bool) []string {
	out := []string{}
	for _, v := range selected {
		if readOnly && v != "search" && v != "read" {
			continue
		}
		if slices.Contains(allowed, v) {
			out = append(out, v)
		}
	}
	return out
}
func policyForSpace(ctx context.Context, tx *gorm.DB, p Policy, uid, spaceID string, lock bool) (Policy, error) {
	if !(p.Enabled || p.OpenAPI) || (uid == spaceID && !p.Personal) || (uid != spaceID && !p.Teams) {
		return Policy{}, grantDenied()
	}
	if uid == spaceID {
		return p, nil
	}
	strength := ""
	if lock {
		strength = "SHARE"
	}
	t, err := readGrantPolicy(ctx, tx, spaceID, strength)
	if err != nil {
		return Policy{}, err
	}
	if !t.Enabled {
		return Policy{}, grantDenied()
	}
	t.Permissions = grantIntersection(t.Permissions, p.Permissions, false)
	return t, nil
}

// Effective 只决定文集级权限。目录和目标版本仍由文档业务层在同一事务里复核。
func Effective(ctx context.Context, tx *gorm.DB, u core.User, c Connection, spaceID, bookID string) ([]string, error) {
	if !core.ValidID(spaceID) || !core.ValidID(bookID) || !slices.ContainsFunc(c.Scopes, func(s Target) bool { return s.SpaceID == spaceID && s.BookID == bookID }) {
		return nil, grantDenied()
	}
	p, err := PlatformPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	policy, err := policyForSpace(ctx, tx, p, u.ID, spaceID, c.locked)
	if err != nil {
		return nil, err
	}
	if !policy.permits(u.ID, bookID) {
		return nil, grantDenied()
	}
	role, _, err := team.Access(core.WithSpace(ctx, spaceID), tx, u.ID, bookID, false)
	if err != nil {
		return nil, err
	}
	archived, err := grantArchived(ctx, tx, bookID)
	if err != nil {
		return nil, err
	}
	allowed := grantIntersection(c.Permissions, policy.Permissions, archived || role == "reader")
	if len(allowed) == 0 {
		return nil, grantDenied()
	}
	return allowed, nil
}
