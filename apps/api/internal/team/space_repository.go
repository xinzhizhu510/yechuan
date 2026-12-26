package team

import (
	"context"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"yechuan/internal/core"
)

func (s spaceService) audit(ctx context.Context, id, action, target, reason string) error {
	if err := s.tx.WithContext(ctx).Table("space_audit").Create(map[string]any{
		"id": core.ID(), "space_id": id, "actor_id": s.actor.ID, "action": action, "target_id": target, "reason": reason, "created_at": gorm.Expr("UTC_TIMESTAMP(6)"),
	}).Error; err != nil {
		return err
	}
	return core.Audit(ctx, s.tx, s.actor.ID, action, "", target)
}

func (s spaceService) personal(ctx context.Context) (spaceAccess, error) {
	var a spaceAccess
	err := s.tx.WithContext(ctx).Table("users u").
		Select("u.id,u.personal_share AS external_enabled,COALESCE(p.pinned,0) AS pinned,COALESCE(p.is_default,0) AS is_default").
		Joins("LEFT JOIN space_preferences p ON p.user_id=u.id AND p.space_id=u.id").
		Where("u.id=? AND u.disabled=0", s.actor.ID).Take(&a).Error
	a.Personal = true
	a.Name = "个人空间"
	a.CanCreate = true
	a.AllowExport = true
	a.Status = "active"
	a.Role = "owner"
	return a, err
}

const teamFields = `s.id,s.code,s.name,s.owner_id,s.status,s.default_create,s.allow_codes,s.allow_share AS external_enabled,s.allow_export,s.description,s.icon,
 s.quota,s.version,s.restore_requested,m.role,m.joined_at,(m.role IN ('owner','admin') OR m.can_create=1) AS can_create`

func (s spaceService) teamAccess(ctx context.Context, id string, write bool) (spaceAccess, error) {
	var a spaceAccess
	// 文档写入和治理操作按照相同次序锁定团队及其成员，避免撤权和正在提交的写入互相穿透。
	if write {
		if _, err := s.lockTeam(ctx, id); err != nil {
			return a, err
		}
	}
	q := s.tx.WithContext(ctx).Table("spaces s").Select(teamFields).
		Joins("JOIN space_members m ON m.space_id=s.id AND m.user_id=? AND m.status='active'", s.actor.ID).
		Joins("JOIN users u ON u.id=m.user_id AND u.disabled=0").Where("s.id=? AND s.status='active'", id)
	if write {
		q = q.Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "m"}})
	}
	err := q.Take(&a).Error
	return a, err
}

func (s spaceService) joinedTeams(ctx context.Context) ([]spaceAccess, error) {
	var items []spaceAccess
	err := s.tx.WithContext(ctx).Table("spaces s").Select(teamFields+`,
 COALESCE(p.pinned,0) AS pinned,COALESCE(p.is_default,0) AS is_default`).
		Joins("JOIN space_members m ON m.space_id=s.id AND m.user_id=? AND m.status='active'", s.actor.ID).
		Joins("LEFT JOIN space_preferences p ON p.user_id=m.user_id AND p.space_id=s.id").
		Where("(s.status='active' OR m.role='owner')").Order("pinned DESC,m.joined_at DESC,s.id").Find(&items).Error
	return items, err
}

func (s spaceService) lockTeam(ctx context.Context, id string) (spaceAdmin, error) {
	var team spaceAdmin
	if !core.ValidID(id) {
		return team, spaceMissing()
	}
	err := s.tx.WithContext(ctx).Table("spaces").Select("id,owner_id,status,name,quota,version,dissolved_at,restore_requested,default_create,allow_codes,UTC_TIMESTAMP(6) <= TIMESTAMPADD(DAY,30,dissolved_at) AS restorable").
		Where("id=?", id).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&team).Error
	return team, spaceAvailable(err)
}

func (s spaceService) personalSharing(ctx context.Context, allow bool) error {
	return s.tx.WithContext(ctx).Table("users").Where("id=?", s.actor.ID).Update("personal_share", allow).Error
}

func teamValues(p spaceSettings) map[string]any {
	m := make(map[string]any)
	for k, v := range map[string]*string{"name": p.Name, "icon": p.Icon, "description": p.Description} {
		if v != nil {
			m[k] = *v
		}
	}
	for k, v := range map[string]*bool{"default_create": p.DefaultCreate, "allow_codes": p.AllowCodes, "allow_share": p.AllowShare, "allow_export": p.AllowExport} {
		if v != nil {
			m[k] = *v
		}
	}
	return m
}
func (s spaceService) insertTeam(ctx context.Context, id string, p spaceSettings) error {
	m := teamValues(p)
	m["id"], m["code"], m["owner_id"] = id, strings.ToUpper(id[:10]), s.actor.ID
	return s.tx.WithContext(ctx).Table("spaces").Create(m).Error
}

func (s spaceService) updateTeam(ctx context.Context, id string, p spaceSettings) error {
	return s.updateSpaceFields(ctx, id, teamValues(p))
}
func (s spaceService) updateSpaceFields(ctx context.Context, id string, fields map[string]any) error {
	fields["version"] = gorm.Expr("version+1")
	return s.tx.WithContext(ctx).Table("spaces").Where("id=?", id).Updates(fields).Error
}

func (s spaceService) setPreference(ctx context.Context, id string, p spacePreference) error {
	user := s.actor.ID
	fields := map[string]any{}
	if p.IsDefault != nil {
		if *p.IsDefault {
			if err := s.tx.WithContext(ctx).Table("space_preferences").Where("user_id=? AND is_default=1", user).Update("is_default", false).Error; err != nil {
				return err
			}
		}
		fields["is_default"] = *p.IsDefault
	}
	if p.Pinned != nil {
		fields["pinned"] = *p.Pinned
	}
	record := map[string]any{"space_id": id, "user_id": user}
	for k, v := range fields {
		record[k] = v
	}
	// 唯一键冲突时不把其他空间的偏好移到本行。
	result := s.tx.WithContext(ctx).Table("space_preferences").Where("user_id=? AND space_id=?", user, id).Updates(fields)
	if result.Error != nil || result.RowsAffected > 0 {
		return result.Error
	}
	var count int64
	if err := s.tx.WithContext(ctx).Table("space_preferences").Where("user_id=? AND space_id=?", user, id).Count(&count).Error; err != nil || count > 0 {
		return err
	}
	if err := s.tx.WithContext(ctx).Table("space_preferences").Create(record).Error; duplicate(err) {
		return spaceConflict()
	} else {
		return err
	}
}

// 每个逻辑文件仅计一次，COS 使用对象元数据，MySQL 原包按分段求和，历史和回收站仍占用存储。
const bytesByBook = `COALESCE((SELECT SUM(OCTET_LENGTH(v.body)+OCTET_LENGTH(v.title)) FROM nodes n JOIN node_versions v ON n.id=v.node_id WHERE n.book_id=b.id),0)
 + COALESCE((SELECT SUM(COALESCE(o.size_bytes,OCTET_LENGTH(a.content))) FROM nodes n JOIN assets a ON n.id=a.node_id LEFT JOIN storage_objects o ON o.kind='assets' AND o.record_id=a.id WHERE n.book_id=b.id),0)
 + COALESCE((SELECT size_bytes FROM storage_objects WHERE kind='imports' AND record_id=b.id),(SELECT SUM(OCTET_LENGTH(content)) FROM book_import_parts WHERE book_id=b.id),0)`

func spaceBytes(ctx context.Context, tx *gorm.DB, id string) (int64, error) {
	var n int64
	err := tx.WithContext(ctx).Raw("SELECT COALESCE(SUM("+bytesByBook+"),0) FROM books b WHERE b.space_id=?", id).Scan(&n).Error
	return n, err
}

const sharedByBook = `(SELECT COUNT(*) FROM share_links l WHERE l.book_id=b.id AND l.revoked=0 AND (l.expires_at IS NULL OR l.expires_at>UTC_TIMESTAMP(6)))`
const reviewByBook = `(SELECT COUNT(*) FROM nodes n WHERE n.book_id=b.id AND n.pending>0)`
const importsByBook = `(SELECT COUNT(*) FROM book_imports i WHERE i.book_id=b.id)`

func (s spaceService) teamSummary(ctx context.Context, a spaceAccess) (spaceSummary, error) {
	var data spaceSummary
	err := s.tx.WithContext(ctx).Raw(`SELECT COUNT(*) AS books,
 COALESCE(SUM(`+bytesByBook+`),0) AS bytes,
 COALESCE(SUM(`+sharedByBook+`),0) AS shares,
 COALESCE(SUM(`+reviewByBook+`),0) AS review,
 COALESCE(SUM(`+importsByBook+`),0) AS imports,
 COALESCE(SUM(IF(m.status='active' AND u.disabled=0,0,1)),0) AS pending_books
 FROM books b JOIN users u ON b.owner_id=u.id
 LEFT JOIN space_members m ON b.space_id=m.space_id AND b.owner_id=m.user_id WHERE b.space_id=?`, a.ID).Scan(&data).Error
	if err != nil {
		return data, err
	}
	data.Quota = a.Quota
	if a.Personal {
		data.Members = 1
		data.PendingBooks = 0
		return data, nil
	}
	err = s.tx.WithContext(ctx).Raw("SELECT COUNT(*) FROM space_members WHERE space_id=? AND status<>'removed'", a.ID).Scan(&data.Members).Error
	return data, err
}

// 列表必须先绑定所在空间或收件人，再按关键词过滤和计数。字段和排序都来自仓储常量。
func spacePage[T any](db *gorm.DB, q spaceQuery, fields, order string) (pageResponse[T], error) {
	out := pageResponse[T]{Page: q.Page, PageSize: q.Size, Items: []T{}}
	var total int64
	if err := db.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return out, err
	}
	out.Total = int(total)
	offset := int64(q.Page-1) * int64(q.Size)
	if offset >= total {
		return out, nil
	}
	err := db.Select(fields).Order(order).Offset(int(offset)).Limit(q.Size).Find(&out.Items).Error
	return out, err
}
