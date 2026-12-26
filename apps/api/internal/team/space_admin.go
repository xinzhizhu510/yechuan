package team

import (
	"context"
	"strings"
	"time"

	"yechuan/internal/core"
)

type spaceAdmin struct {
	ID               string     `json:"id"`
	Name             string     `json:"name"`
	Code             string     `json:"code"`
	Status           string     `json:"status"`
	OwnerID          string     `json:"ownerId"`
	OwnerName        string     `json:"ownerName"`
	OwnerDisabled    bool       `json:"ownerDisabled"`
	Members          int        `json:"members"`
	Bytes            int64      `json:"bytes"`
	Quota            int64      `json:"quota"`
	RestoreRequested bool       `json:"restoreRequested"`
	DissolvedAt      *time.Time `json:"dissolvedAt"`
	Version          int        `json:"version"`
	DefaultCreate    bool       `json:"-"`
	AllowCodes       bool       `json:"-"`
	Restorable       bool       `json:"-"`
}
type spaceLifecycle struct {
	Action   string `json:"action"`
	Name     string `json:"name"`
	Password string `json:"password"`
}
type spaceAdminChange struct {
	Action     string `json:"action"`
	Version    int    `json:"version"`
	Quota      *int64 `json:"quota"`
	TargetID   string `json:"targetId"`
	TargetName string `json:"targetName"`
	Reason     string `json:"reason"`
}
type spaceLog struct {
	ID        string    `json:"id"`
	ActorName string    `json:"actorName"`
	Action    string    `json:"action"`
	TargetID  string    `json:"targetId"`
	CreatedAt time.Time `json:"createdAt"`
}

func (s spaceService) logs(ctx context.Context, r spaceRoute, q spaceQuery) (any, error) {
	if _, err := s.team(ctx, r.id, false, true); err != nil {
		return nil, err
	}
	return s.queryLogs(ctx, r.id, q)
}

func (s spaceService) lifecycle(ctx context.Context, r spaceRoute, p spaceLifecycle) (any, error) {
	a, err := s.lockTeam(ctx, r.id)
	if err != nil {
		return nil, err
	}
	if a.OwnerID != s.actor.ID {
		return nil, spaceMissing()
	}
	switch p.Action {
	case "dissolve":
		if a.Status != "active" {
			return nil, spaceConflict()
		}
		if p.Name != a.Name {
			return nil, core.Error(400, "name_mismatch", "请输入当前团队的完整名称")
		}
		if err = verifyPassword(ctx, s.tx, s.actor.ID, p.Password); err != nil {
			return nil, err
		}
		err = s.stopTeam(ctx, r.id, "dissolved")
	case "restore":
		if a.Status != "dissolved" || !a.Restorable || a.RestoreRequested {
			return nil, spaceConflict()
		}
		err = s.updateSpaceFields(ctx, r.id, map[string]any{"restore_requested": true})
	default:
		return nil, spaceInvalid()
	}
	if err != nil {
		return nil, err
	}
	return nil, s.audit(ctx, r.id, "space.lifecycle."+p.Action, r.id, "")
}

func (s spaceService) adminList(ctx context.Context, _ spaceRoute, q spaceQuery) (any, error) {
	if !s.actor.Admin {
		return nil, forbidden()
	}
	return s.queryAdmin(ctx, q)
}

func (s spaceService) adminChange(ctx context.Context, r spaceRoute, p spaceAdminChange) (any, error) {
	if !s.actor.Admin {
		return nil, forbidden()
	}
	a, err := s.lockTeam(ctx, r.id)
	if err != nil {
		return nil, err
	}
	if a.Version != p.Version {
		return nil, spaceConflict()
	}
	target, reason := a.ID, ""
	switch p.Action {
	case "suspend":
		if a.Status != "active" {
			return nil, spaceConflict()
		}
		err = s.stopTeam(ctx, a.ID, "suspended")
	case "resume", "restore":
		if p.Action == "resume" && a.Status != "suspended" || p.Action == "restore" && (a.Status != "dissolved" || !a.RestoreRequested || !a.Restorable) {
			return nil, spaceConflict()
		}
		err = s.updateSpaceFields(ctx, a.ID, map[string]any{"status": "active", "dissolved_at": nil, "restore_requested": false})
	case "quota":
		if p.Quota == nil || *p.Quota < 0 || *p.Quota > 1<<53-1 {
			return nil, core.Error(400, "invalid_quota", "请输入有效的团队容量，0 表示不限")
		}
		err = s.updateSpaceFields(ctx, a.ID, map[string]any{"quota": *p.Quota})
	case "replaceOwner":
		// 平台管理员不能接管可用所有者的团队，失联核验后也只能指定现有正常成员。
		previous, err := s.member(ctx, a.ID, a.OwnerID)
		if err != nil {
			return nil, err
		}
		if !previous.Disabled || a.Status == "dissolved" {
			return nil, forbidden()
		}
		reason = strings.TrimSpace(p.Reason)
		if !validName(reason, 200) {
			return nil, core.Error(400, "invalid_reason", "请填写 1 到 200 字核验理由")
		}
		target = p.TargetID
		if target == "" {
			target, err = activeTeamUser(ctx, s.tx, a.ID, p.TargetName)
			if err != nil {
				return nil, spaceAvailable(err)
			}
		}
		if !core.ValidID(target) {
			return nil, spaceInvalid()
		}
		if err = s.switchOwner(ctx, a.ID, a.OwnerID, target); err != nil {
			return nil, err
		}
	default:
		return nil, spaceInvalid()
	}
	if err != nil {
		return nil, err
	}
	return nil, s.audit(ctx, a.ID, "space.platform."+p.Action, target, reason)
}

func (s spaceService) switchOwner(ctx context.Context, id, old, next string) error {
	if old == next {
		return spaceConflict()
	}
	a, err := s.member(ctx, id, old)
	if err != nil {
		return err
	}
	b, err := s.member(ctx, id, next)
	if err != nil {
		return err
	}
	if a.Role != "owner" || !b.valid() {
		return spaceConflict()
	}
	a.Role = "member"
	b.Role = "owner"
	if err = s.writeMember(ctx, id, a); err != nil {
		return err
	}
	if err = s.writeMember(ctx, id, b); err != nil {
		return err
	}
	if err = s.cancelInvites(ctx, id, a.ID); err != nil {
		return err
	}
	if err = s.expireOwnerTransfers(ctx, id); err != nil {
		return err
	}
	return s.updateSpaceFields(ctx, id, map[string]any{"owner_id": next})
}
