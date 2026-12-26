package team

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"yechuan/internal/core"
)

// 每个实例只在当前鉴权事务内使用，不缓存来自上一次请求的身份或角色。
type spaceService struct {
	tx    *gorm.DB
	actor core.User
}

type spaceAccess struct {
	ID               string    `json:"id"`
	Name             string    `json:"name"`
	Personal         bool      `json:"personal"`
	Code             string    `json:"code"`
	Role             string    `json:"role"`
	Status           string    `json:"status"`
	CanCreate        bool      `json:"canCreate"`
	AllowShare       bool      `json:"allowShare"`
	AllowExport      bool      `json:"allowExport"`
	Pinned           bool      `json:"pinned"`
	IsDefault        bool      `json:"isDefault"`
	JoinedAt         time.Time `json:"joinedAt"`
	Description      string    `json:"description"`
	Icon             string    `json:"icon"`
	DefaultCreate    bool      `json:"defaultCreate"`
	AllowCodes       bool      `json:"allowCodes"`
	ExternalEnabled  bool      `json:"externalEnabled"`
	RestoreRequested bool      `json:"restoreRequested"`
	Version          int       `json:"version"`
	Quota            int64     `json:"-"`
	OwnerID          string    `json:"-"`
}

func (a spaceAccess) manages() bool { return !a.Personal && (a.Role == "owner" || a.Role == "admin") }

type spacesResponse struct {
	Items         []spaceAccess `json:"items"`
	CanCreateTeam bool          `json:"canCreateTeam"`
	AllowExternal bool          `json:"allowExternal"`
	Pending       int           `json:"pending"`
}
type spaceResult struct {
	ID string `json:"id"`
}
type spaceSettings struct {
	Name          *string `json:"name"`
	Icon          *string `json:"icon"`
	Description   *string `json:"description"`
	AllowShare    *bool   `json:"allowShare"`
	AllowExport   *bool   `json:"allowExport"`
	AllowCodes    *bool   `json:"allowCodes"`
	DefaultCreate *bool   `json:"defaultCreate"`
	Version       int     `json:"version"`
}
type spacePreference struct {
	Pinned    *bool `json:"pinned"`
	IsDefault *bool `json:"isDefault"`
}
type spaceSummary struct {
	Members      int   `json:"members"`
	Books        int   `json:"books"`
	Bytes        int64 `json:"bytes"`
	Quota        int64 `json:"quota"`
	Shares       int   `json:"shares"`
	PendingBooks int   `json:"pendingBooks"`
	Imports      int   `json:"imports"`
	Review       int   `json:"review"`
}
type spaceQuery struct {
	listQuery
	action, from, to, userID string
}

func spaceMissing() error {
	return core.Error(404, "space_not_found", "空间不存在或已无权访问")
}
func spaceConflict() error {
	return core.Error(409, "space_conflict", "团队状态已变化，请刷新后重试")
}
func spaceInvalid() error {
	return core.Error(400, "invalid_space", "请检查团队名称、资料与设置")
}
func spaceAvailable(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return spaceMissing()
	}
	return err
}

func currentSpace(ctx context.Context, tx *gorm.DB, uid string, write bool) (spaceAccess, error) {
	return (spaceService{tx, core.User{ID: uid}}).access(ctx, core.SpaceID(ctx, uid), write)
}
func (s spaceService) access(ctx context.Context, id string, write bool) (spaceAccess, error) {
	if !core.ValidID(id) {
		return spaceAccess{}, spaceMissing()
	}
	policy, err := spacePolicy(ctx, s.tx, write)
	if err != nil {
		return spaceAccess{}, err
	}
	var a spaceAccess
	if id == s.actor.ID {
		a, err = s.personal(ctx)
	} else {
		a, err = s.teamAccess(ctx, id, write)
	}
	a.AllowShare = a.ExternalEnabled && policy.AllowExternal
	return a, spaceAvailable(err)
}
func (s spaceService) team(ctx context.Context, id string, write, manager bool) (spaceAccess, error) {
	a, err := s.access(ctx, id, write)
	if err != nil {
		return a, err
	}
	if a.Personal || manager && !a.manages() {
		return a, forbidden()
	}
	return a, nil
}
func spacePolicy(ctx context.Context, tx *gorm.DB, write bool) (accountPolicy, error) {
	if write {
		return lockingPlatformPolicy(ctx, tx)
	}
	return platformPolicy(ctx, tx)
}
func mayCreateTeam(u core.User, p accountPolicy) bool { return u.Admin || p.AllowTeams && u.CanCreate }

func (s spaceService) list(ctx context.Context) (any, error) {
	p, err := platformPolicy(ctx, s.tx)
	if err != nil {
		return nil, err
	}
	home, err := s.personal(ctx)
	if err != nil {
		return nil, spaceAvailable(err)
	}
	teams, err := s.joinedTeams(ctx)
	if err != nil {
		return nil, err
	}
	out := spacesResponse{Items: append([]spaceAccess{home}, teams...), CanCreateTeam: mayCreateTeam(s.actor, p), AllowExternal: p.AllowExternal}
	for i := range out.Items {
		out.Items[i].AllowShare = out.Items[i].ExternalEnabled && p.AllowExternal && out.Items[i].Status == "active"
	}
	out.Pending, err = s.invitationCount(ctx)
	return out, err
}

// 有配额时，当前事务须已取得空间锁。按写入后的逻辑字节检查，超额由外层回滚所有版本和附件。
func CheckQuota(ctx context.Context, tx *gorm.DB, uid string) error {
	a, err := currentSpace(ctx, tx, uid, true)
	if err != nil || a.Quota == 0 {
		return err
	}
	n, err := spaceBytes(ctx, tx, a.ID)
	if err != nil {
		return err
	}
	if n > a.Quota {
		return core.Error(409, "space_quota", "团队存储额度不足，请联系管理员")
	}
	return nil
}

func (p *spaceSettings) validate(newTeam bool) error {
	if p.Name != nil {
		v := strings.TrimSpace(*p.Name)
		if !validName(v, 40) || utf8.RuneCountInString(v) < 2 {
			return spaceInvalid()
		}
		p.Name = &v
	} else if newTeam {
		return spaceInvalid()
	}
	if p.Description != nil {
		v := strings.TrimSpace(*p.Description)
		if utf8.RuneCountInString(v) > 200 {
			return spaceInvalid()
		}
		p.Description = &v
	}
	if p.Icon != nil {
		v := strings.TrimSpace(*p.Icon)
		if v != "" && !validName(v, 4) {
			return spaceInvalid()
		}
		p.Icon = &v
	}
	return nil
}

func (s spaceService) create(ctx context.Context, _ spaceRoute, p spaceSettings) (any, error) {
	policy, err := lockingPlatformPolicy(ctx, s.tx)
	if err != nil {
		return nil, err
	}
	if !mayCreateTeam(s.actor, policy) || p.AllowShare != nil && *p.AllowShare && !policy.AllowExternal {
		return nil, forbidden()
	}
	if err = p.validate(true); err != nil {
		return nil, err
	}
	id := core.ID()
	if err = s.insertTeam(ctx, id, p); err != nil {
		return nil, err
	}
	if err = insertSpaceMember(ctx, s.tx, id, s.actor.ID, "owner", false); err != nil {
		return nil, err
	}
	return spaceResult{id}, s.audit(ctx, id, "space.create", id, "")
}

func (s spaceService) settings(ctx context.Context, r spaceRoute, p spaceSettings) (any, error) {
	a, err := s.access(ctx, r.id, true)
	if err != nil {
		return nil, err
	}
	if a.Role != "owner" && !a.manages() {
		return nil, forbidden()
	}
	if err = p.validate(false); err != nil {
		return nil, err
	}
	if p.AllowShare != nil && *p.AllowShare && !a.AllowShare {
		policy, err := platformPolicy(ctx, s.tx)
		if err != nil {
			return nil, err
		}
		if !policy.AllowExternal {
			return nil, forbidden()
		}
	}
	if a.Personal {
		if p.AllowShare == nil || p.AllowExport != nil || p.AllowCodes != nil || p.Name != nil || p.Description != nil || p.Icon != nil || p.DefaultCreate != nil {
			return nil, spaceInvalid()
		}
		err = s.personalSharing(ctx, *p.AllowShare)
	} else {
		if a.Role != "owner" && (p.AllowShare != nil && *p.AllowShare != a.ExternalEnabled || p.AllowExport != nil && *p.AllowExport != a.AllowExport) {
			return nil, forbidden()
		}
		if a.Version != p.Version {
			return nil, spaceConflict()
		}
		err = s.updateTeam(ctx, a.ID, p)
	}
	if err != nil {
		return nil, err
	}
	if p.AllowShare != nil && !*p.AllowShare {
		if err = revokeAccountShares(ctx, s.tx, s.actor.ID, "b.space_id=? AND s.mode<>'members'", a.ID); err != nil {
			return nil, err
		}
	}
	if p.AllowCodes != nil && !*p.AllowCodes {
		if err = s.stopCodes(ctx, a.ID); err != nil {
			return nil, err
		}
	}
	return nil, s.audit(ctx, a.ID, "space.settings", a.ID, "")
}

func (s spaceService) preference(ctx context.Context, r spaceRoute, p spacePreference) (any, error) {
	if p.Pinned == nil && p.IsDefault == nil {
		return nil, spaceInvalid()
	}
	if _, err := s.access(ctx, r.id, true); err != nil {
		return nil, err
	}
	return nil, s.setPreference(ctx, r.id, p)
}
func (s spaceService) summary(ctx context.Context, r spaceRoute, _ spaceQuery) (any, error) {
	a, err := s.access(ctx, r.id, false)
	if err != nil {
		return nil, err
	}
	if !a.Personal && !a.manages() {
		return nil, forbidden()
	}
	return s.teamSummary(ctx, a)
}
