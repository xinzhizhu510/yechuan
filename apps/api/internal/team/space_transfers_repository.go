package team

import (
	"context"
	"gorm.io/gorm"
)

const assetVisible = `(b.owner_id=viewer.id OR (b.deleted=0 AND (b.visibility='team' OR (b.visibility='members' AND bm.user_id IS NOT NULL))))`
const spaceAssetFields = `b.id,b.owner_id,u.nickname AS owner_name,
 IF(` + assetVisible + `,b.name,'') AS name,
 b.archived,b.deleted,b.version,IF(m.status='active' AND u.disabled=0,0,1) AS pending,
 ` + sharedByBook + ` AS shares,` + importsByBook + ` AS imports,` + reviewByBook + ` AS review`

func (s spaceService) assetBase(ctx context.Context, id string) *gorm.DB {
	return s.tx.WithContext(ctx).Table("books b").
		Joins("JOIN users u ON u.id=b.owner_id").Joins("JOIN users viewer ON viewer.id=?", s.actor.ID).
		Joins("LEFT JOIN space_members m ON m.space_id=b.space_id AND m.user_id=b.owner_id").
		Joins("LEFT JOIN book_members bm ON bm.book_id=b.id AND bm.user_id=viewer.id").Where("b.space_id=?", id)
}

func (s spaceService) queryAssets(ctx context.Context, id string, q spaceQuery) (pageResponse[spaceAsset], error) {
	db := s.assetBase(ctx, id)
	if q.userID != "" {
		db = db.Where("b.owner_id=?", q.userID)
	}
	if q.Keyword != "" {
		// 不能通过筛选命中数反推出本应隐藏的标题。
		db = db.Where("(LOCATE(?,u.nickname)>0 OR ("+assetVisible+" AND LOCATE(?,b.name)>0))", q.Keyword, q.Keyword)
	}
	return spacePage[spaceAsset](db, q, spaceAssetFields, "pending DESC,b.id")
}

func (s spaceService) asset(ctx context.Context, id, key string) (spaceAsset, error) {
	var b spaceAsset
	err := s.assetBase(ctx, id).Where("b.id=?", key).Select(spaceAssetFields).Take(&b).Error
	return b, spaceAvailable(err)
}

type spaceSnapshotNode struct {
	ID        string
	ParentID  string
	Position  int
	Version   int
	Published int
	Pending   int
	TrashRoot string
	Withdrawn bool
}

func (s spaceService) transferNodes(ctx context.Context, id string) ([]spaceSnapshotNode, error) {
	var nodes []spaceSnapshotNode
	err := s.tx.WithContext(ctx).Table("nodes").Select("id,parent_id,position,version,published,pending,trash_root,withdrawn").Where("book_id=?", id).Order("id").Find(&nodes).Error
	return nodes, err
}

const transferFields = `t.id,t.kind,t.target_id,v.nickname AS target_name,t.actor_id,u.nickname AS actor_name,t.reason,
 (SELECT COUNT(*) FROM space_transfer_books b WHERE b.transfer_id=t.id) AS books,
 IF(t.status='pending' AND t.expires_at<=UTC_TIMESTAMP(6),'expired',t.status) AS status,t.expires_at,t.created_at`

func (s spaceService) transferBase(ctx context.Context, id string) *gorm.DB {
	return s.tx.WithContext(ctx).Table("space_transfers t").Joins("JOIN users u ON u.id=t.actor_id").Joins("JOIN users v ON v.id=t.target_id").Where("t.space_id=?", id)
}

func (s spaceService) queryTransfers(ctx context.Context, a spaceAccess, q spaceQuery) (pageResponse[spaceTransfer], error) {
	db := s.transferBase(ctx, a.ID)
	if !a.manages() {
		db = db.Where("(t.actor_id=? OR t.target_id=?)", s.actor.ID, s.actor.ID)
	}
	if q.Keyword != "" {
		db = db.Where("(LOCATE(?,u.nickname)>0 OR LOCATE(?,v.nickname)>0)", q.Keyword, q.Keyword)
	}
	return spacePage[spaceTransfer](db, q, transferFields, "t.created_at DESC,t.id")
}

func (s spaceService) oneTransfer(ctx context.Context, id, key string) (spaceTransfer, error) {
	var t spaceTransfer
	err := s.transferBase(ctx, id).Select(transferFields).Where("t.id=? AND (t.actor_id=? OR t.target_id=?)", key, s.actor.ID, s.actor.ID).Take(&t).Error
	return t, spaceAvailable(err)
}
func (s spaceService) storeTransfer(ctx context.Context, id, key string, p spaceTransferInput, items []spaceBookSnapshot) error {
	err := s.tx.WithContext(ctx).Table("space_transfers").Create(map[string]any{
		"id": key, "space_id": id, "actor_id": s.actor.ID, "target_id": p.TargetID, "kind": p.Kind, "reason": p.Reason, "created_at": gorm.Expr("UTC_TIMESTAMP(6)"),
		"expires_at": gorm.Expr("TIMESTAMPADD(HOUR,24,UTC_TIMESTAMP(6))"),
	}).Error
	if err != nil || len(items) == 0 {
		return err
	}
	rows := make([]map[string]any, 0, len(items))
	for _, b := range items {
		rows = append(rows, map[string]any{"transfer_id": key, "book_id": b.ID, "version": b.Version, "owner_id": b.OwnerID, "snapshot": b.Snapshot})
	}
	return s.tx.WithContext(ctx).Table("space_transfer_books").Create(&rows).Error
}

func (s spaceService) finish(ctx context.Context, id, status string) error {
	return changedSpaceRow(s.tx.WithContext(ctx).Exec("UPDATE space_transfers SET status=? WHERE id=? AND status='pending' AND expires_at>UTC_TIMESTAMP(6)", status, id))
}
func (s spaceService) transferBooks(ctx context.Context, id string) ([]spaceBookSnapshot, error) {
	var items []spaceBookSnapshot
	err := s.tx.WithContext(ctx).Table("space_transfer_books").Select("book_id AS id,version,owner_id,snapshot").Where("transfer_id=?", id).Order("book_id").Find(&items).Error
	return items, err
}
func (s spaceService) removeBookRoles(ctx context.Context, id, previous, next string) error {
	return s.tx.WithContext(ctx).Exec("DELETE FROM book_members WHERE book_id=? AND user_id IN (?,?)", id, previous, next).Error
}
