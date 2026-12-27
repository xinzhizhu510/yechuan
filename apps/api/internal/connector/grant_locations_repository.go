package connector

import (
	"context"

	"gorm.io/gorm"
	"yechuan/internal/core"
	"yechuan/internal/team"
)

type grantSpace struct {
	ID   string `gorm:"column:id"`
	Name string `gorm:"column:name"`
}
type grantBook struct {
	ID       string `gorm:"column:id"`
	Name     string `gorm:"column:name"`
	Role     string `gorm:"column:role"`
	Archived bool   `gorm:"column:archived"`
}
type grantNode struct {
	ID     string `gorm:"column:id"`
	Parent string `gorm:"column:parent_id"`
	Kind   string `gorm:"column:kind"`
	Title  string `gorm:"column:title"`
	BookID string `gorm:"column:book_id"`
}

func grantSpaces(ctx context.Context, tx *gorm.DB, uid string) ([]grantSpace, error) {
	var rows []grantSpace
	err := tx.WithContext(ctx).Table("spaces AS s").Select("s.id,s.name").
		Joins("JOIN space_members AS m ON s.id=m.space_id AND m.status='active' AND m.user_id=?", uid).
		Where("s.status='active'").Order("s.name,s.id").Find(&rows).Error
	return append([]grantSpace{{uid, "个人空间"}}, rows...), err
}
func grantBooks(ctx context.Context, tx *gorm.DB, uid string, ids []string) ([]grantBook, error) {
	var rows []grantBook
	query := team.SearchableBooks(ctx, tx, uid, "")
	if len(ids) > 0 {
		query = query.Where("b.id IN ?", ids)
	}
	err := query.Select(`b.id,b.name,b.archived,
 CASE WHEN b.owner_id=? THEN 'owner' ELSE COALESCE(m.member_role,'reader') END AS role`, uid).
		Order("b.name,b.id").Find(&rows).Error
	return rows, err
}

// 只批量读取授权范围内的目录和父链元数据，阅读者仅能看到发布版路径。
func grantNodes(ctx context.Context, tx *gorm.DB, ids []string, editor, external bool) ([]grantNode, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var nodes []grantNode
	err := tx.WithContext(ctx).Table("nodes AS n").Select("n.id,n.book_id,n.parent_id,n.kind,COALESCE(v.title,'') AS title").
		Joins("LEFT JOIN node_versions AS v ON n.id=v.node_id AND v.version=IF(?,n.version,n.published) AND (?=0 OR n.kind='folder')", editor, external).
		Where("n.book_id IN ? AND n.trash_root=''", ids).Order("n.book_id,n.position,n.id").Find(&nodes).Error
	return nodes, err
}
func grantTeamTargets(ctx context.Context, tx *gorm.DB, id string, p Policy) error {
	var count int64
	if len(p.Users) > 0 {
		if err := tx.WithContext(ctx).Table("space_members m").Joins("JOIN users u ON u.id=m.user_id AND u.disabled=0").Where("m.space_id=? AND m.status='active' AND m.user_id IN ?", id, p.Users).Count(&count).Error; err != nil {
			return err
		}
		if int(count) != len(p.Users) {
			return grantInvalid("请仅选择当前团队的有效成员")
		}
	}
	if len(p.Books) > 0 {
		if err := tx.WithContext(ctx).Table("books").Where("space_id=? AND deleted=0 AND id IN ?", id, p.Books).Count(&count).Error; err != nil {
			return err
		}
		if int(count) != len(p.Books) {
			return grantInvalid("请仅选择当前团队的有效文集")
		}
	}
	return nil
}

// 团队撤权只影响本团队。未变更授权的其他空间仍按原操作号查询回执，
// 仅继承紧邻的前一版，禁止恢复更早被停用、撤销或令牌轮换作废的操作。
func carryGrantRequests(ctx context.Context, tx *gorm.DB, row grantRecord, space string) error {
	for _, table := range []string{"connector_events", "connector_staged"} {
		if err := tx.WithContext(ctx).Table(table).Where("connection_id=? AND grant_version=? AND space_id<>?", row.ID, row.Version-1, space).Update("grant_version", row.Version).Error; err != nil {
			return err
		}
	}
	return nil
}

func expireGrantRequests(ctx context.Context, tx *gorm.DB, row grantRecord) error {
	if err := tx.WithContext(ctx).Table("connector_events").Where("connection_id=? AND grant_version<? AND state='needs_confirmation'", row.ID, row.Version).Update("state", "expired").Error; err != nil {
		return err
	}
	return tx.WithContext(ctx).Where("connection_id=? AND grant_version<?", row.ID, row.Version).Delete(&staged{}).Error
}

func grantSpaceAudit(ctx context.Context, tx *gorm.DB, scopeID string, actor core.User, action, target string) error {
	if scopeID == "platform" {
		return nil
	}
	return tx.WithContext(ctx).Table("space_audit").Create(map[string]any{"id": core.ID(), "space_id": scopeID, "actor_id": actor.ID, "action": action, "target_id": target, "reason": "", "created_at": gorm.Expr("UTC_TIMESTAMP(6)")}).Error
}
