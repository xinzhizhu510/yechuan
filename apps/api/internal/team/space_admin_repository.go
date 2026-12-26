package team

import (
	"context"

	"gorm.io/gorm"
)

func (s spaceService) stopTeam(ctx context.Context, id, status string) error {
	fields := map[string]any{"status": status, "restore_requested": false}
	if status == "dissolved" {
		fields["dissolved_at"] = gorm.Expr("UTC_TIMESTAMP(6)")
	}
	if err := s.updateSpaceFields(ctx, id, fields); err != nil {
		return err
	}
	// 恢复团队不会重新激活旧链接、审批或交接。
	if err := revokeAccountShares(ctx, s.tx, s.actor.ID, "b.space_id=?", id); err != nil {
		return err
	}
	if err := s.tx.WithContext(ctx).Exec("UPDATE space_invites SET status='revoked' WHERE space_id=? AND status='pending' AND used<seats", id).Error; err != nil {
		return err
	}
	return s.tx.WithContext(ctx).Exec("UPDATE space_transfers SET status='cancelled' WHERE space_id=? AND status='pending'", id).Error
}

func (s spaceService) expireOwnerTransfers(ctx context.Context, id string) error {
	return s.tx.WithContext(ctx).Exec("UPDATE space_transfers SET status='cancelled' WHERE space_id=? AND kind='owner' AND status='pending'", id).Error
}
func (s spaceService) queryAdmin(ctx context.Context, q spaceQuery) (pageResponse[spaceAdmin], error) {
	db := s.tx.WithContext(ctx).Table("spaces s").Joins("JOIN users u ON u.id=s.owner_id")
	if q.Keyword != "" {
		db = db.Where("(LOCATE(?,s.name)>0 OR LOCATE(?,CONVERT(s.code USING utf8mb4))>0 OR LOCATE(?,u.name)>0)", q.Keyword, q.Keyword, q.Keyword)
	}
	fields := `s.id,s.name,s.owner_id,s.code,s.status,s.quota,s.restore_requested,s.dissolved_at,s.version,
 u.name AS owner_name,u.disabled AS owner_disabled,
 (SELECT COUNT(*) FROM space_members m WHERE m.space_id=s.id AND m.status<>'removed') AS members,
 COALESCE((SELECT SUM(` + bytesByBook + `) FROM books b WHERE b.space_id=s.id),0) AS bytes`
	return spacePage[spaceAdmin](db, q, fields, "s.restore_requested DESC,s.name,s.id")
}
func (s spaceService) queryLogs(ctx context.Context, id string, q spaceQuery) (pageResponse[spaceLog], error) {
	db := s.tx.WithContext(ctx).Table("space_audit a").Joins("JOIN users u ON u.id=a.actor_id").Where("a.space_id=?", id)
	if q.Keyword != "" {
		db = db.Where("(LOCATE(?,u.name)>0 OR LOCATE(?,u.nickname)>0)", q.Keyword, q.Keyword)
	}
	if q.action != "" {
		db = db.Where("a.action=?", q.action)
	}
	if q.from != "" {
		db = db.Where("a.created_at>=?", q.from)
	}
	if q.to != "" {
		db = db.Where("a.created_at < TIMESTAMPADD(DAY,1,?)", q.to)
	}
	return spacePage[spaceLog](db, q, "a.id,u.nickname AS actor_name,a.action,a.target_id,a.created_at", "a.created_at DESC,a.id")
}
