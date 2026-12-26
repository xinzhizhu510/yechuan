package share

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"yechuan/internal/core"
	"yechuan/internal/team"
)

func (m management) checkTarget(ctx context.Context, nodeID string, expected *int) error {
	var target struct {
		Kind      string `gorm:"column:kind"`
		Published int    `gorm:"column:published"`
	}
	query := m.tx.WithContext(ctx).Table("nodes").Select("kind,published").Where("book_id=? AND trash_root=''", m.book)
	if nodeID != "" {
		query = query.Where("id=?", nodeID)
	} else {
		query = query.Where("kind='doc' AND published>0")
	}
	err := query.Take(&target).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if nodeID == "" {
			return invalidLink("文集还没有已发布文档")
		}
		return core.Error(404, "node_not_found", "文档不存在或已移除")
	}
	if err != nil {
		return err
	}
	if target.Kind != "doc" || target.Published == 0 {
		return invalidLink("只能分享已发布的文档")
	}
	// 弹窗打开后可能有新版本发布。只比较已确认的版本，不能由客户端选择任意历史快照。
	if expected != nil && target.Published != *expected {
		return core.Error(409, "share_changed", "发布版已更新，请关闭弹窗并核对新版本后再分享。")
	}
	return nil
}

func (m management) recipients(ctx context.Context, names []string) ([]memberRecord, error) {
	if len(names) == 0 {
		return nil, nil
	}
	var recipients []memberRecord
	err := m.tx.WithContext(ctx).Table("users AS u").Select("u.id AS user_id").
		Joins("JOIN books AS b ON b.id=?", m.book).
		Joins("LEFT JOIN book_members AS bm ON bm.book_id=b.id AND bm.user_id=u.id").
		Joins("JOIN space_members AS sm ON sm.space_id=b.space_id AND sm.user_id=u.id AND sm.status='active'").
		Where("u.disabled=0 AND u.name IN ?", names).
		Where("(b.owner_id=u.id OR b.visibility='team' OR (b.visibility='members' AND bm.user_id IS NOT NULL))").
		Find(&recipients).Error
	if err != nil {
		return nil, err
	}
	if len(recipients) != len(names) {
		return nil, invalidLink("部分成员不存在或未获文集访问权限")
	}
	return recipients, nil
}

func (m management) insert(ctx context.Context, link linkRecord, members []memberRecord) error {
	if err := m.tx.WithContext(ctx).Create(&link).Error; err != nil {
		return err
	}
	if len(members) > 0 {
		for i := range members {
			members[i].ShareID = link.ID
		}
		if err := m.tx.WithContext(ctx).Create(&members).Error; err != nil {
			return err
		}
	}
	if !link.Fixed {
		return nil
	}
	// 文集锁内只捕获发布指针，目录名称也按该版本读取；不复制正文或历史草稿。
	query := `INSERT INTO share_versions(share_id,node_id,version)
 SELECT ?,id,published FROM nodes WHERE book_id=? AND published>0 AND trash_root=''`
	args := []any{link.ID, m.book}
	if link.NodeID != "" {
		query += " AND id=? AND kind='doc'"
		args = append(args, link.NodeID)
	}
	result := m.tx.WithContext(ctx).Exec(query, args...)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return invalidLink("没有可供分享的已发布内容")
	}
	return nil
}

func (m management) lockForRevoke(ctx context.Context) error {
	var row struct {
		ID string `gorm:"column:id"`
	}
	err := team.SearchableBooks(ctx, m.tx, m.uid, m.book).Select("b.id").
		Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate, Table: clause.Table{Name: "b"}}).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return missingLink()
	}
	return err
}

func (m management) disable(ctx context.Context, id string) error {
	result := m.tx.WithContext(ctx).Model(&linkRecord{}).
		Where("book_id=? AND id=? AND revoked=0", m.book, id).Update("revoked", true)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 1 {
		return nil
	}
	if err := m.requireLink(ctx, id); err != nil {
		return err
	}
	return core.Error(409, "share_revoked", "分享已撤销，请刷新列表")
}

func (m management) requireLink(ctx context.Context, id string) error {
	var row linkRecord
	err := m.tx.WithContext(ctx).Select("id").Where("book_id=? AND id=?", m.book, id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return missingLink()
	}
	return err
}

type linkRow struct {
	Link      linkRecord `gorm:"embedded"`
	Creator   string     `gorm:"column:creator"`
	Title     string     `gorm:"column:title"`
	Version   int        `gorm:"column:version"`
	Available bool       `gorm:"column:available"`
}

// 不读取口令。只有当前仍具管理权的创建者及有效的发布范围才能形成可用链接。
// 名单里至少一位成员仍有文集权限。固定文集取快照与当前发布集合的交集，
// 后来新增的文档不会使失效快照重新可用。
const linkFields = `s.id,s.token,s.node_id,s.mode,s.fixed,s.allow_copy,s.allow_download,s.allow_export,s.revoked,
 s.expires_at,s.max_visits,s.visits,s.created_at,u.name AS creator,
 IF(s.node_id='',b.name,COALESCE(v.title,'已下线文档')) AS title,COALESCE(sv.version,0) AS version,
 (u.disabled=0 AND (b.space_id=s.creator_id OR EXISTS(
   SELECT 1 FROM space_members cm WHERE cm.space_id=b.space_id AND cm.user_id=s.creator_id AND cm.status='active'
 )) AND (b.owner_id=s.creator_id OR (b.visibility<>'private' AND COALESCE(bm.member_role='admin',0))) AND
 (s.mode<>'members' OR EXISTS(
   SELECT 1 FROM share_members AS sm JOIN users AS recipient ON recipient.id=sm.user_id AND recipient.disabled=0
   JOIN space_members AS rm ON rm.user_id=sm.user_id AND rm.status='active'
   WHERE rm.space_id=b.space_id AND sm.share_id=s.id AND
   (b.owner_id=sm.user_id OR b.visibility='team' OR (b.visibility='members' AND EXISTS(
     SELECT 1 FROM book_members AS member_access WHERE member_access.book_id=b.id AND member_access.user_id=sm.user_id
   )))
 )) AND
 IF(s.node_id<>'',v.node_id IS NOT NULL,EXISTS(
   SELECT 1 FROM nodes AS d WHERE d.book_id=s.book_id AND d.kind='doc' AND d.trash_root='' AND d.published>0
   AND (s.fixed=0 OR EXISTS(
     SELECT 1 FROM share_versions AS f WHERE f.share_id=s.id AND f.node_id=d.id
   ))
 ))) AS available`

func (m management) links(ctx context.Context, q pageQuery) ([]linkRow, int, error) {
	var total int64
	var rows []linkRow
	base := m.tx.WithContext(ctx).Table("share_links AS s").Where("s.book_id=?", m.book)
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	offset := int64(q.page-1) * int64(q.size)
	if offset >= total {
		return rows, int(total), nil
	}
	err := base.Select(linkFields).
		Joins("JOIN books AS b ON b.id=s.book_id").
		Joins("JOIN users AS u ON u.id=s.creator_id").
		Joins("LEFT JOIN book_members AS bm ON bm.book_id=b.id AND bm.user_id=s.creator_id").
		Joins("LEFT JOIN nodes AS n ON n.book_id=s.book_id AND n.id=s.node_id AND n.kind='doc' AND n.trash_root='' AND n.published>0").
		Joins("LEFT JOIN share_versions AS sv ON sv.share_id=s.id AND sv.node_id=s.node_id").
		Joins("LEFT JOIN node_versions AS v ON v.node_id=n.id AND v.version=IF(s.fixed,sv.version,n.published)").
		Order("s.created_at DESC,s.id DESC").Limit(q.size).Offset(int(offset)).Find(&rows).Error
	return rows, int(total), err
}

func (m management) memberNames(ctx context.Context, rows []linkRow) (map[string][]string, error) {
	var ids []string
	for _, row := range rows {
		if row.Link.Mode == "members" {
			ids = append(ids, row.Link.ID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	var labels []struct {
		ID   string `gorm:"column:share_id"`
		Name string `gorm:"column:name"`
	}
	err := m.tx.WithContext(ctx).Table("share_members AS sm").Select("sm.share_id,u.name").
		Joins("JOIN users AS u ON u.id=sm.user_id").Where("sm.share_id IN ?", ids).
		Order("u.name,u.id").Find(&labels).Error
	if err != nil {
		return nil, err
	}
	names := make(map[string][]string, len(ids))
	for _, label := range labels {
		names[label.ID] = append(names[label.ID], label.Name)
	}
	return names, nil
}

func (m management) history(ctx context.Context, id string, q pageQuery, out pageResult[visitSummary]) (pageResult[visitSummary], error) {
	if err := m.requireLink(ctx, id); err != nil {
		return out, err
	}
	var total int64
	query := m.tx.WithContext(ctx).Table("share_visits AS a").Where("a.share_id=?", id)
	if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return out, err
	}
	out.Total = int(total)
	offset := int64(q.page-1) * int64(q.size)
	if offset >= total {
		return out, nil
	}
	err := query.Select("COALESCE(u.name,'匿名访客') AS visitor,a.created_at").
		Joins("LEFT JOIN users AS u ON u.id=a.user_id").Order("a.created_at DESC,a.digest DESC").
		Offset(int(offset)).Limit(q.size).Find(&out.Items).Error
	return out, err
}
