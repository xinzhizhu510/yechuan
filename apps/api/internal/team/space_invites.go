package team

import (
	"context"
	"crypto/sha256"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"yechuan/internal/core"
)

type spaceInvite struct {
	ID        string    `json:"id"`
	SpaceID   string    `json:"spaceId"`
	SpaceName string    `json:"spaceName"`
	SpaceCode string    `json:"spaceCode"`
	Inviter   string    `json:"inviter"`
	Kind      string    `json:"kind"`
	ExpiresAt time.Time `json:"expiresAt"`
	Seats     int       `json:"seats"`
	Used      int       `json:"used"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
	TargetID  string    `json:"-"`
}
type spaceInvitation struct {
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Days  int    `json:"days"`
	Seats int    `json:"seats"`
}
type spaceJoin struct {
	Code     string `json:"code"`
	InviteID string `json:"inviteId"`
	Reason   string `json:"reason"`
}
type spaceJoined struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}
type spaceRequest struct {
	ID        string    `json:"id"`
	SpaceID   string    `json:"spaceId"`
	SpaceName string    `json:"spaceName"`
	SpaceCode string    `json:"spaceCode"`
	UserID    string    `json:"userId"`
	Name      string    `json:"name"`
	Nickname  string    `json:"nickname"`
	Reason    string    `json:"reason"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
	InviteID  string    `json:"-"`
}
type spaceDecision struct {
	Action string `json:"action"`
}

func inviteExpired() error {
	return core.Error(409, "invite_unavailable", "邀请已失效、已用完或团队已停用，请重新索取邀请")
}
func inviteMismatch() error {
	return core.Error(403, "invite_mismatch", "此邀请无法用于当前账号，请更换账号或联系邀请人")
}

func (p *spaceInvitation) validate(allowCodes bool) error {
	invalid := core.Error(400, "invalid_invite", "请检查邀请方式、有效期、名额与定向账号")
	if p.Kind == "" {
		p.Kind = "review"
	}
	if p.Kind != "review" && p.Kind != "direct" && p.Kind != "target" {
		return invalid
	}
	p.Name = strings.TrimSpace(p.Name)
	if p.Kind == "target" {
		if !validName(p.Name, 64) {
			return invalid
		}
	} else if !allowCodes {
		return forbidden()
	} else if p.Name != "" {
		return invalid
	}
	if p.Days == 0 {
		p.Days = 7
	}
	if p.Days != 1 && p.Days != 7 && p.Days != 30 {
		return invalid
	}
	if p.Seats == 0 {
		p.Seats = 1
	}
	if p.Seats < 1 || p.Seats > 1000 || p.Kind != "review" && p.Seats != 1 {
		return invalid
	}
	return nil
}

func (s spaceService) invite(ctx context.Context, r spaceRoute, p spaceInvitation) (any, error) {
	a, err := s.team(ctx, r.id, true, true)
	if err != nil {
		return nil, err
	}
	if err = p.validate(a.AllowCodes); err != nil {
		return nil, err
	}
	var target *string
	if p.Kind == "target" {
		id, err := findUserID(ctx, s.tx, p.Name)
		// 目标不存在也创建不可兑现的定向凭据，响应、列表和审计均不透露账号存在性。
		if err == nil {
			target = &id
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}
	id, code := core.ID(), core.ID()
	hash := sha256.Sum256([]byte(code))
	if err = s.storeInvite(ctx, a.ID, id, hash[:], target, p); err != nil {
		return nil, err
	}
	return spacePreview{code}, s.audit(ctx, a.ID, "space.invite.create", id, "")
}

func (s spaceService) invites(ctx context.Context, r spaceRoute, q spaceQuery) (any, error) {
	if r.id != "" {
		if _, err := s.team(ctx, r.id, false, true); err != nil {
			return nil, err
		}
	}
	return s.queryInvites(ctx, r.id, q)
}
func (s spaceService) revoke(ctx context.Context, r spaceRoute, _ spaceEmpty) (any, error) {
	if _, err := s.team(ctx, r.id, true, true); err != nil {
		return nil, err
	}
	if err := s.stopInvite(ctx, r.id, r.item, "revoked"); err != nil {
		return nil, err
	}
	return nil, s.audit(ctx, r.id, "space.invite.revoke", r.item, "")
}
func (s spaceService) decline(ctx context.Context, r spaceRoute, _ spaceEmpty) (any, error) {
	i, err := getInvite(ctx, s.tx, spaceJoin{InviteID: r.item})
	if err != nil {
		return nil, err
	}
	if i.TargetID != s.actor.ID {
		return nil, spaceMissing()
	}
	if _, err = s.lockTeam(ctx, i.SpaceID); err != nil {
		return nil, err
	}
	if err = s.stopInvite(ctx, i.SpaceID, r.item, "declined"); err != nil {
		return nil, err
	}
	return nil, s.audit(ctx, i.SpaceID, "space.invite.decline", r.item, "")
}

func previewSpaceInvite(ctx context.Context, db *gorm.DB, code string) (spaceInvite, error) {
	i, err := getInvite(ctx, db, spaceJoin{Code: strings.TrimSpace(code)})
	if err != nil {
		return i, err
	}
	if i.Status != "pending" {
		return i, inviteExpired()
	}
	return i, nil
}

// 限邀请注册时，账号名额与入队名额分开。注册不会把用户直接加入团队，失败则连同登记一起回滚。
func spaceInviteValid(ctx context.Context, tx *gorm.DB, code string) (bool, error) {
	if !core.ValidID(code) {
		return false, nil
	}
	return reserveInviteRegistration(ctx, tx, code)
}

func (s spaceService) join(ctx context.Context, _ spaceRoute, p spaceJoin) (any, error) {
	p.Code = strings.TrimSpace(p.Code)
	p.Reason = strings.TrimSpace(p.Reason)
	if utf8.RuneCountInString(p.Reason) > 200 {
		return nil, core.Error(400, "invalid_reason", "申请理由最多 200 字")
	}
	i, err := getInvite(ctx, s.tx, p)
	if err != nil {
		return nil, err
	}
	if i.Kind == "target" && i.TargetID != s.actor.ID {
		return nil, inviteMismatch()
	}
	if p.InviteID != "" && i.Kind != "target" {
		return nil, inviteExpired()
	}
	// 先取得团队串行化锁，再复核名额、审批状态和加入身份，防止并发重复消费最后一个名额。
	a, err := s.lockTeam(ctx, i.SpaceID)
	if err != nil {
		return nil, err
	}
	if a.Status != "active" {
		return nil, inviteExpired()
	}
	m, err := s.joinCandidate(ctx, i.SpaceID, s.actor.ID)
	if err != nil {
		return nil, err
	}
	if m.valid() {
		return spaceJoined{i.SpaceID, "active"}, nil
	}
	if m.Status == "suspended" || m.Status == "removed" && i.Kind != "target" {
		return nil, inviteMismatch()
	}
	if m.Books > 0 {
		return nil, core.Error(409, "space_handover", "请联系团队所有者完成原文集交接后重新加入")
	}
	i, err = getInvite(ctx, s.tx, p)
	if err != nil {
		return nil, err
	}
	if i.Status != "pending" {
		return nil, inviteExpired()
	}
	if i.Kind == "review" {
		created, err := s.apply(ctx, i, p.Reason)
		if err == nil && created {
			err = s.audit(ctx, i.SpaceID, "space.request.create", i.ID, "")
		}
		return spaceJoined{i.SpaceID, "pending"}, err
	}
	if err = s.admit(ctx, a, s.actor.ID, i.ID, m.Status == "removed"); err != nil {
		return nil, err
	}
	return spaceJoined{i.SpaceID, "active"}, s.audit(ctx, i.SpaceID, "space.invite.accept", i.ID, "")
}

func (s spaceService) requests(ctx context.Context, r spaceRoute, q spaceQuery) (any, error) {
	if r.id != "" {
		if _, err := s.team(ctx, r.id, false, true); err != nil {
			return nil, err
		}
	}
	return s.queryRequests(ctx, r.id, q)
}

func (s spaceService) withdraw(ctx context.Context, r spaceRoute, _ spaceEmpty) (any, error) {
	row, err := s.oneRequest(ctx, "", r.item)
	if err != nil {
		return nil, err
	}
	if _, err = s.lockTeam(ctx, row.SpaceID); err != nil {
		return nil, err
	}
	if err = s.setRequest(ctx, row.ID, "withdrawn"); err != nil {
		return nil, err
	}
	return nil, s.audit(ctx, row.SpaceID, "space.request.withdraw", row.ID, "")
}

func (s spaceService) decide(ctx context.Context, r spaceRoute, p spaceDecision) (any, error) {
	if p.Action != "approve" && p.Action != "reject" {
		return nil, spaceInvalid()
	}
	a, err := s.team(ctx, r.id, true, true)
	if err != nil {
		return nil, err
	}
	row, err := s.oneRequest(ctx, a.ID, r.item)
	if err != nil {
		return nil, err
	}
	if row.Status != "pending" {
		return nil, inviteExpired()
	}
	status := "approved"
	if p.Action == "reject" {
		status = "rejected"
	}
	if err = s.setRequest(ctx, row.ID, status); err != nil {
		return nil, err
	}
	if p.Action == "approve" {
		m, err := s.joinCandidate(ctx, a.ID, row.UserID)
		if err != nil {
			return nil, err
		}
		if m.Status != "" || m.Disabled {
			return nil, spaceConflict()
		}
		if err = s.admit(ctx, spaceAdmin{ID: a.ID, DefaultCreate: a.DefaultCreate}, row.UserID, row.InviteID, false); err != nil {
			return nil, err
		}
	}
	return nil, s.audit(ctx, a.ID, "space.request."+p.Action, row.ID, "")
}
