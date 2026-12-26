package team

import (
	"context"

	"gorm.io/gorm"
)

const memberFields = `m.user_id AS id,u.name,u.nickname,m.role,m.status,m.joined_at,m.version,m.can_create,u.disabled`
const ownedBooks = `(SELECT COUNT(*) FROM books b WHERE b.space_id=m.space_id AND b.owner_id=m.user_id) AS books`

func (s spaceService) queryMembers(ctx context.Context, a spaceAccess, q spaceQuery) (pageResponse[spaceMember], error) {
	db := s.tx.WithContext(ctx).Table("space_members m").Joins("JOIN users u ON u.id=m.user_id").Where("m.space_id=? AND m.status<>'removed'", a.ID)
	fields := memberFields + ",0 AS books"
	if a.manages() {
		fields = memberFields + "," + ownedBooks
	} else {
		db = db.Where("m.status='active' AND u.disabled=0")
	}
	if q.Keyword != "" {
		db = db.Where("(LOCATE(?,u.name)>0 OR LOCATE(?,u.nickname)>0)", q.Keyword, q.Keyword)
	}
	return spacePage[spaceMember](db, q, fields, "m.role,m.joined_at,m.user_id")
}

func (s spaceService) member(ctx context.Context, id, uid string) (spaceMember, error) {
	var m spaceMember
	err := s.tx.WithContext(ctx).Table("space_members m").Select(memberFields+","+ownedBooks).
		Joins("JOIN users u ON u.id=m.user_id").Where("m.space_id=? AND m.user_id=?", id, uid).Take(&m).Error
	return m, spaceAvailable(err)
}

func insertSpaceMember(ctx context.Context, tx *gorm.DB, id, uid, role string, create bool) error {
	return tx.WithContext(ctx).Table("space_members").Create(map[string]any{
		"space_id": id, "user_id": uid, "role": role, "can_create": create, "joined_at": gorm.Expr("UTC_TIMESTAMP(6)"),
	}).Error
}

func (s spaceService) writeMember(ctx context.Context, id string, m spaceMember) error {
	return s.tx.WithContext(ctx).Table("space_members").Where("space_id=? AND user_id=?", id, m.ID).
		Updates(map[string]any{"role": m.Role, "status": m.Status, "can_create": m.CanCreate, "version": gorm.Expr("version+1")}).Error
}

func (s spaceService) cancelInvites(ctx context.Context, id, uid string) error {
	return s.tx.WithContext(ctx).Exec(`UPDATE space_invites SET status='revoked' WHERE space_id=? AND (actor_id=? OR target_id=?) AND status='pending' AND used<seats`, id, uid, uid).Error
}

// 正式离队后清空此身份在当前团队中的全部授权。保留正文、讨论和历史作者。
func (s spaceService) clearTeamAccess(ctx context.Context, id, uid string, remove bool) error {
	if err := s.tx.WithContext(ctx).Exec("UPDATE space_transfers SET status='cancelled' WHERE space_id=? AND status='pending' AND (actor_id=? OR target_id=?)", id, uid, uid).Error; err != nil {
		return err
	}
	if err := s.tx.WithContext(ctx).Exec("UPDATE space_requests SET status='withdrawn' WHERE space_id=? AND user_id=? AND status='pending'", id, uid).Error; err != nil {
		return err
	}
	if err := s.tx.WithContext(ctx).Exec("DELETE v FROM share_visits v JOIN share_links l ON v.share_id=l.id JOIN books b ON b.id=l.book_id WHERE b.space_id=? AND v.user_id=?", id, uid).Error; err != nil {
		return err
	}
	if !remove {
		return nil
	}
	for _, q := range []string{
		"DELETE r FROM share_members r JOIN share_links l ON l.id=r.share_id JOIN books b ON l.book_id=b.id WHERE b.space_id=? AND r.user_id=?",
		"UPDATE books b JOIN book_members m ON b.id=m.book_id SET b.version=b.version+1 WHERE b.space_id=? AND m.user_id=?",
		"DELETE m FROM book_members m JOIN books b ON m.book_id=b.id WHERE b.space_id=? AND m.user_id=?",
		"DELETE p FROM book_preferences p JOIN books b ON p.book_id=b.id WHERE b.space_id=? AND p.user_id=?",
		"DELETE p FROM node_stars p JOIN nodes n ON p.node_id=n.id JOIN books b ON n.book_id=b.id WHERE b.space_id=? AND p.user_id=?",
		"DELETE FROM search_folders WHERE space_id=? AND user_id=?",
		"DELETE FROM space_preferences WHERE space_id=? AND user_id=?",
	} {
		if err := s.tx.WithContext(ctx).Exec(q, id, uid).Error; err != nil {
			return err
		}
	}
	return nil
}

// 平台停用不改变成员角色。撤销未接受的凭据与申请，恢复账号后不会自动复活。
func invalidateUserMemberships(ctx context.Context, tx *gorm.DB, uid string) error {
	if err := tx.WithContext(ctx).Exec("UPDATE space_invites SET status='revoked' WHERE (actor_id=? OR target_id=?) AND status='pending' AND used<seats", uid, uid).Error; err != nil {
		return err
	}
	if err := tx.WithContext(ctx).Exec("UPDATE space_transfers SET status='cancelled' WHERE (actor_id=? OR target_id=?) AND status='pending'", uid, uid).Error; err != nil {
		return err
	}
	return tx.WithContext(ctx).Exec("UPDATE space_requests SET status='withdrawn' WHERE user_id=? AND status='pending'", uid).Error
}
