package team

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"yechuan/internal/core"
)

type spaceAsset struct {
	ID        string `json:"id"`
	OwnerID   string `json:"ownerId"`
	OwnerName string `json:"ownerName"`
	Name      string `json:"name"`
	Archived  bool   `json:"archived"`
	Deleted   bool   `json:"deleted"`
	Version   int    `json:"version"`
	Pending   bool   `json:"pending"`
	Shares    int    `json:"shares"`
	Imports   int    `json:"imports"`
	Review    int    `json:"review"`
}

type spaceTransfer struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"`
	TargetID   string    `json:"targetId"`
	TargetName string    `json:"targetName"`
	ActorID    string    `json:"actorId"`
	ActorName  string    `json:"actorName"`
	Reason     string    `json:"reason"`
	Books      int       `json:"books"`
	Status     string    `json:"status"`
	ExpiresAt  time.Time `json:"expiresAt"`
	CreatedAt  time.Time `json:"createdAt"`
}

type spaceBookInput struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
}
type spaceBookSnapshot struct {
	ID       string
	Version  int
	OwnerID  string
	Snapshot []byte
}

type spaceTransferInput struct {
	Kind     string           `json:"kind"`
	TargetID string           `json:"targetId"`
	Password string           `json:"password"`
	Reason   string           `json:"reason"`
	Books    []spaceBookInput `json:"books"`
}

func (s spaceService) assets(ctx context.Context, r spaceRoute, q spaceQuery) (any, error) {
	a, err := s.team(ctx, r.id, false, false)
	if err != nil {
		return nil, err
	}
	if !a.manages() {
		q.userID = s.actor.ID
	}
	return s.queryAssets(ctx, a.ID, q)
}
func (s spaceService) transfers(ctx context.Context, r spaceRoute, q spaceQuery) (any, error) {
	a, err := s.team(ctx, r.id, false, false)
	if err != nil {
		return nil, err
	}
	return s.queryTransfers(ctx, a, q)
}

func (p *spaceTransferInput) validate(uid, role string) error {
	if !core.ValidID(p.TargetID) || p.TargetID == uid {
		return core.Error(400, "invalid_target", "请选择其他有效成员接收交接")
	}
	p.Reason = strings.TrimSpace(p.Reason)
	if p.Reason != "" && !validName(p.Reason, 200) {
		return spaceInvalid()
	}
	if p.Kind == "owner" {
		if role != "owner" {
			return forbidden()
		}
		if len(p.Books) != 0 {
			return spaceInvalid()
		}
		return nil
	}
	if p.Kind != "books" || len(p.Books) == 0 || len(p.Books) > 100 {
		return core.Error(400, "invalid_handover", "每次请选择 1 到 100 本不同的文集")
	}
	sort.Slice(p.Books, func(i, j int) bool { return p.Books[i].ID < p.Books[j].ID })
	for i, b := range p.Books {
		if !core.ValidID(b.ID) || b.Version < 1 || i > 0 && p.Books[i-1].ID == b.ID {
			return spaceInvalid()
		}
	}
	return nil
}

func (s spaceService) transfer(ctx context.Context, r spaceRoute, p spaceTransferInput) (any, error) {
	a, err := s.team(ctx, r.id, true, false)
	if err != nil {
		return nil, err
	}
	if err = p.validate(s.actor.ID, a.Role); err != nil {
		return nil, err
	}
	target, err := s.member(ctx, a.ID, p.TargetID)
	if err != nil {
		return nil, err
	}
	if !target.valid() {
		return nil, spaceConflict()
	}
	password := p.Kind == "owner"
	items := make([]spaceBookSnapshot, 0, len(p.Books))
	for _, book := range p.Books {
		item, err := s.inspectBook(ctx, a.ID, book.ID, s.actor.ID, a.Role)
		if err != nil {
			return nil, err
		}
		if item.Version != book.Version {
			return nil, conflict()
		}
		if item.OwnerID != s.actor.ID {
			if p.Reason == "" {
				return nil, core.Error(400, "reason_required", "接管待交接文集需要填写理由")
			}
			password = true
		}
		items = append(items, item)
	}
	if password {
		if err = verifyPassword(ctx, s.tx, s.actor.ID, p.Password); err != nil {
			return nil, err
		}
	}
	if p.Kind == "owner" {
		if err = s.expireOwnerTransfers(ctx, a.ID); err != nil {
			return nil, err
		}
	}
	id := core.ID()
	if err = s.storeTransfer(ctx, a.ID, id, p, items); err != nil {
		return nil, err
	}
	return spaceResult{id}, s.audit(ctx, a.ID, "space.transfer."+p.Kind, id, p.Reason)
}

// 交接只传文集身份和版本，锁内比较快照。团队管理者不能凭清单查看未授权的标题或正文。
func (s spaceService) inspectBook(ctx context.Context, id, key, actor, role string) (spaceBookSnapshot, error) {
	var item spaceBookSnapshot
	b, err := s.asset(ctx, id, key)
	if err != nil {
		return item, err
	}
	if b.OwnerID != actor && (role != "owner" || !b.Pending) {
		return item, forbidden()
	}
	nodes, err := s.transferNodes(ctx, key)
	if err != nil {
		return item, err
	}
	b.Name = ""
	b.OwnerName = ""
	data, err := json.Marshal([]any{b, nodes})
	if err != nil {
		return item, err
	}
	digest := sha256.Sum256(data)
	return spaceBookSnapshot{b.ID, b.Version, b.OwnerID, digest[:]}, nil
}

func (s spaceService) finishTransfer(ctx context.Context, r spaceRoute, p spaceDecision) (any, error) {
	a, err := s.team(ctx, r.id, true, false)
	if err != nil {
		return nil, err
	}
	t, err := s.oneTransfer(ctx, a.ID, r.item)
	if err != nil {
		return nil, err
	}
	if t.Status != "pending" {
		return nil, spaceConflict()
	}
	switch p.Action {
	case "cancel":
		if s.actor.ID != t.ActorID {
			return nil, forbidden()
		}
		err = s.finish(ctx, t.ID, "cancelled")
	case "decline", "accept":
		if s.actor.ID != t.TargetID {
			return nil, forbidden()
		}
		if p.Action == "decline" {
			err = s.finish(ctx, t.ID, "declined")
		} else {
			if err = s.finish(ctx, t.ID, "accepted"); err != nil {
				return nil, err
			}
			err = s.receive(ctx, a.ID, t)
		}
	default:
		return nil, spaceInvalid()
	}
	if err != nil {
		return nil, err
	}
	return nil, s.audit(ctx, a.ID, "space.transfer."+p.Action, t.ID, "")
}

func (s spaceService) receive(ctx context.Context, id string, t spaceTransfer) error {
	actor, err := s.member(ctx, id, t.ActorID)
	if err != nil {
		return err
	}
	if !actor.valid() {
		return spaceConflict()
	}
	if t.Kind == "owner" {
		return s.switchOwner(ctx, id, t.ActorID, t.TargetID)
	}
	items, err := s.transferBooks(ctx, t.ID)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		return spaceConflict()
	}
	for _, stored := range items {
		now, err := s.inspectBook(ctx, id, stored.ID, t.ActorID, actor.Role)
		if err != nil {
			return err
		}
		if !bytes.Equal(now.Snapshot, stored.Snapshot) || now.Version != stored.Version || now.OwnerID != stored.OwnerID {
			return core.Error(409, "handover_changed", "交接清单有变更，请重新发起交接")
		}
		if err = replaceOwner(ctx, s.tx, stored.ID, t.TargetID); err != nil {
			return err
		}
		// 离队交接与日常转让不同，原负责人不会保留文集管理员权限。
		if err = s.removeBookRoles(ctx, stored.ID, stored.OwnerID, t.TargetID); err != nil {
			return err
		}
		if err = recordChange(ctx, s.tx, s.actor.ID, stored.ID, "book.handover", t.TargetID); err != nil {
			return err
		}
	}
	return nil
}
