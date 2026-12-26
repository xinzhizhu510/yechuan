package team

import (
	"context"
	"crypto/sha256"
	"errors"

	"gorm.io/gorm"
	"yechuan/internal/core"
)

const inviteOpen = `i.status='pending' AND i.used<i.seats AND i.expires_at>UTC_TIMESTAMP(6) AND s.status='active' AND (i.kind='target' OR s.allow_codes=1)`
const inviteFields = `i.id,i.space_id,s.name AS space_name,s.code AS space_code,u.nickname AS inviter,i.kind,i.expires_at,i.seats,i.used,i.created_at,
 CASE WHEN i.status<>'pending' THEN i.status WHEN i.used>=i.seats THEN 'full'
 WHEN ` + inviteOpen + ` THEN 'pending' ELSE 'expired' END AS status`
const requestFields = `r.id,r.space_id,s.name AS space_name,s.code AS space_code,r.user_id,u.name,u.nickname,r.reason,r.created_at,r.invite_id,
 CASE WHEN r.status='pending' AND NOT(` + inviteOpen + `) THEN 'expired' ELSE r.status END AS status`

func (s spaceService) storeInvite(ctx context.Context, id, key string, digest []byte, target *string, p spaceInvitation) error {
	return s.tx.WithContext(ctx).Table("space_invites").Create(map[string]any{
		"id": key, "space_id": id, "actor_id": s.actor.ID, "target_id": target, "kind": p.Kind, "seats": p.Seats, "digest": digest,
		"created_at": gorm.Expr("UTC_TIMESTAMP(6)"), "expires_at": gorm.Expr("TIMESTAMPADD(DAY,?,UTC_TIMESTAMP(6))", p.Days),
	}).Error
}

func inviteBase(ctx context.Context, db *gorm.DB) *gorm.DB {
	return db.WithContext(ctx).Table("space_invites i").Joins("JOIN spaces s ON s.id=i.space_id").Joins("JOIN users u ON u.id=i.actor_id")
}
func getInvite(ctx context.Context, db *gorm.DB, p spaceJoin) (spaceInvite, error) {
	var i spaceInvite
	q := inviteBase(ctx, db).Select(inviteFields + ",COALESCE(i.target_id,'') AS target_id")
	if core.ValidID(p.Code) && p.InviteID == "" {
		hash := sha256.Sum256([]byte(p.Code))
		q = q.Where("i.digest=?", hash[:])
	} else if core.ValidID(p.InviteID) && p.Code == "" {
		q = q.Where("i.id=? AND i.kind='target'", p.InviteID)
	} else {
		return i, inviteExpired()
	}
	err := q.Take(&i).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return i, inviteExpired()
	}
	return i, err
}

func reserveInviteRegistration(ctx context.Context, db *gorm.DB, code string) (bool, error) {
	hash := sha256.Sum256([]byte(code))
	result := db.WithContext(ctx).Exec(`UPDATE space_invites i JOIN spaces s ON s.id=i.space_id SET i.registrations=i.registrations+1
 WHERE i.digest=? AND i.kind<>'target' AND i.registrations<i.seats AND `+inviteOpen, hash[:])
	return result.RowsAffected == 1, result.Error
}

func (s spaceService) queryInvites(ctx context.Context, id string, q spaceQuery) (pageResponse[spaceInvite], error) {
	db := inviteBase(ctx, s.tx)
	if id != "" {
		db = db.Where("i.space_id=?", id)
	} else {
		db = db.Where("i.target_id=?", s.actor.ID)
	}
	if q.Keyword != "" {
		db = db.Where("(LOCATE(?,s.name)>0 OR LOCATE(?,u.nickname)>0)", q.Keyword, q.Keyword)
	}
	return spacePage[spaceInvite](db, q, inviteFields, "i.created_at DESC,i.id")
}
func (s spaceService) invitationCount(ctx context.Context) (int, error) {
	var n int64
	err := inviteBase(ctx, s.tx).Where("i.target_id=? AND "+inviteOpen, s.actor.ID).Count(&n).Error
	return int(n), err
}

func changedSpaceRow(result *gorm.DB) error {
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return spaceConflict()
	}
	return nil
}
func (s spaceService) stopCodes(ctx context.Context, id string) error {
	return s.tx.WithContext(ctx).Exec("UPDATE space_invites SET status='revoked' WHERE space_id=? AND status='pending' AND kind<>'target' AND used<seats", id).Error
}
func (s spaceService) stopInvite(ctx context.Context, id, key, status string) error {
	return changedSpaceRow(s.tx.WithContext(ctx).Exec("UPDATE space_invites SET status=? WHERE space_id=? AND id=? AND status='pending' AND used<seats AND expires_at>UTC_TIMESTAMP(6)", status, id, key))
}

func (s spaceService) joinCandidate(ctx context.Context, id, uid string) (spaceMember, error) {
	var m spaceMember
	err := s.tx.WithContext(ctx).Table("users u").Select(`u.id,u.disabled,COALESCE(m.status,'') AS status,`+ownedBooks).
		Joins("LEFT JOIN space_members m ON u.id=m.user_id AND m.space_id=?", id).
		Where("u.id=?", uid).Take(&m).Error
	return m, spaceAvailable(err)
}

func (s spaceService) apply(ctx context.Context, i spaceInvite, reason string) (bool, error) {
	var n int64
	err := s.requestBase(ctx).Where("r.space_id=? AND r.user_id=? AND r.status='pending' AND "+inviteOpen, i.SpaceID, s.actor.ID).Count(&n).Error
	if err != nil || n > 0 {
		return false, err
	}
	err = s.tx.WithContext(ctx).Table("space_requests").Create(map[string]any{"id": core.ID(), "space_id": i.SpaceID, "invite_id": i.ID, "user_id": s.actor.ID, "reason": reason, "created_at": gorm.Expr("UTC_TIMESTAMP(6)")}).Error
	return true, err
}

func (s spaceService) admit(ctx context.Context, a spaceAdmin, uid, invite string, rejoin bool) error {
	result := s.tx.WithContext(ctx).Exec(`UPDATE space_invites SET used=used+1
 WHERE id=? AND space_id=? AND status='pending' AND used<seats AND expires_at>UTC_TIMESTAMP(6)
 AND (kind<>'target' OR target_id=?)`, invite, a.ID, uid)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return inviteExpired()
	}
	if rejoin {
		err := changedSpaceRow(s.tx.WithContext(ctx).Exec(`UPDATE space_members SET role='member',status='active',can_create=?,version=version+1,joined_at=UTC_TIMESTAMP(6)
  WHERE space_id=? AND user_id=? AND status='removed'`, a.DefaultCreate, a.ID, uid))
		if err != nil {
			return err
		}
	} else if err := insertSpaceMember(ctx, s.tx, a.ID, uid, "member", a.DefaultCreate); err != nil {
		return err
	}
	if err := s.tx.WithContext(ctx).Exec("UPDATE space_requests SET status='withdrawn' WHERE space_id=? AND user_id=? AND status='pending'", a.ID, uid).Error; err != nil {
		return err
	}
	return s.tx.WithContext(ctx).Exec("UPDATE space_invites SET status='revoked' WHERE space_id=? AND target_id=? AND status='pending' AND used<seats", a.ID, uid).Error
}

func (s spaceService) requestBase(ctx context.Context) *gorm.DB {
	return s.tx.WithContext(ctx).Table("space_requests r").Joins("JOIN spaces s ON s.id=r.space_id").
		Joins("JOIN users u ON u.id=r.user_id").Joins("JOIN space_invites i ON i.id=r.invite_id AND i.space_id=r.space_id")
}
func (s spaceService) requestScope(ctx context.Context, id string) *gorm.DB {
	db := s.requestBase(ctx)
	if id != "" {
		return db.Where("r.space_id=?", id)
	}
	return db.Where("r.user_id=?", s.actor.ID)
}

func (s spaceService) oneRequest(ctx context.Context, id, key string) (spaceRequest, error) {
	var r spaceRequest
	err := s.requestScope(ctx, id).Select(requestFields).Where("r.id=?", key).Take(&r).Error
	return r, spaceAvailable(err)
}
func (s spaceService) setRequest(ctx context.Context, key, status string) error {
	return changedSpaceRow(s.tx.WithContext(ctx).Exec("UPDATE space_requests SET status=? WHERE id=? AND status='pending'", status, key))
}
func (s spaceService) queryRequests(ctx context.Context, id string, q spaceQuery) (pageResponse[spaceRequest], error) {
	db := s.requestScope(ctx, id)
	if q.Keyword != "" {
		db = db.Where("(LOCATE(?,s.name)>0 OR LOCATE(?,u.name)>0 OR LOCATE(?,u.nickname)>0)", q.Keyword, q.Keyword, q.Keyword)
	}
	return spacePage[spaceRequest](db, q, requestFields, "r.created_at DESC,r.id")
}
