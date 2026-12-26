package team

import (
	"context"
	"time"

	"yechuan/internal/core"
)

type spaceMember struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Nickname  string    `json:"nickname"`
	Role      string    `json:"role"`
	Status    string    `json:"status"`
	CanCreate bool      `json:"canCreate"`
	JoinedAt  time.Time `json:"joinedAt"`
	Books     int       `json:"books"`
	Disabled  bool      `json:"disabled"`
	Version   int       `json:"version"`
}

type spaceMemberChange struct {
	Action    string `json:"action"`
	Role      string `json:"role"`
	CanCreate *bool  `json:"canCreate"`
	Version   int    `json:"version"`
}

func (m spaceMember) valid() bool { return m.Status == "active" && !m.Disabled }
func (s spaceService) members(ctx context.Context, r spaceRoute, q spaceQuery) (any, error) {
	a, err := s.team(ctx, r.id, false, false)
	if err != nil {
		return nil, err
	}
	return s.queryMembers(ctx, a, q)
}

func allowedMemberChange(actor string, m spaceMember, p spaceMemberChange) error {
	if actor != "owner" && actor != "admin" || m.Role == "owner" || actor == "admin" && (m.Role != "member" || p.Role == "admin") {
		return forbidden()
	}
	if m.Status == "removed" || m.Version != p.Version {
		return spaceConflict()
	}
	if p.Action != "update" && (p.Role != "" || p.CanCreate != nil) {
		return spaceInvalid()
	}
	switch p.Action {
	case "update":
		if p.Role != "" && p.Role != "admin" && p.Role != "member" || p.Role == "" && p.CanCreate == nil {
			return spaceInvalid()
		}
		if !m.valid() {
			return spaceConflict()
		}
	case "suspend":
		if m.Status != "active" {
			return spaceConflict()
		}
	case "resume":
		if m.Status != "suspended" || m.Disabled {
			return spaceConflict()
		}
	case "remove":
	default:
		return spaceInvalid()
	}
	return nil
}

func (s spaceService) changeMember(ctx context.Context, r spaceRoute, p spaceMemberChange) (any, error) {
	a, err := s.team(ctx, r.id, true, true)
	if err != nil {
		return nil, err
	}
	if r.item == s.actor.ID {
		return nil, forbidden()
	}
	m, err := s.member(ctx, r.id, r.item)
	if err != nil {
		return nil, err
	}
	if err = allowedMemberChange(a.Role, m, p); err != nil {
		return nil, err
	}
	switch p.Action {
	case "update":
		next := m
		if p.CanCreate != nil {
			next.CanCreate = *p.CanCreate
		}
		if p.Role != "" {
			next.Role = p.Role
		}
		if m.Role == "admin" && next.Role == "member" {
			if err = s.cancelInvites(ctx, r.id, m.ID); err != nil {
				return nil, err
			}
		}
		err = s.writeMember(ctx, r.id, next)
	case "resume":
		m.Status = "active"
		err = s.writeMember(ctx, r.id, m)
	case "suspend", "remove":
		err = s.disableMember(ctx, r.id, m, p.Action == "remove")
	}
	if err != nil {
		return nil, err
	}
	return nil, s.audit(ctx, r.id, "space.member."+p.Action, r.item, "")
}

func (s spaceService) leave(ctx context.Context, r spaceRoute, _ spaceEmpty) (any, error) {
	a, err := s.team(ctx, r.id, true, false)
	if err != nil {
		return nil, err
	}
	if a.Role == "owner" {
		return nil, core.Error(409, "space_owner", "请先转让团队所有权")
	}
	m, err := s.member(ctx, r.id, s.actor.ID)
	if err != nil {
		return nil, err
	}
	if m.Books > 0 {
		return nil, core.Error(409, "space_handover", "请先完成负责文集的交接")
	}
	if err = s.disableMember(ctx, r.id, m, true); err != nil {
		return nil, err
	}
	return nil, s.audit(ctx, r.id, "space.member.leave", m.ID, "")
}

func (s spaceService) disableMember(ctx context.Context, id string, m spaceMember, remove bool) error {
	m.Status = "suspended"
	if remove {
		m.Role, m.CanCreate, m.Status = "member", false, "removed"
	}
	if err := s.writeMember(ctx, id, m); err != nil {
		return err
	}
	if err := s.cancelInvites(ctx, id, m.ID); err != nil {
		return err
	}
	if err := revokeAccountShares(ctx, s.tx, s.actor.ID, "b.space_id=? AND (s.creator_id=? OR b.owner_id=?)", id, m.ID, m.ID); err != nil {
		return err
	}
	return s.clearTeamAccess(ctx, id, m.ID, remove)
}
