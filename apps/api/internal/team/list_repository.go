package team

import (
	"context"

	"gorm.io/gorm"

	"yechuan/internal/core"
)

func queryUsers(ctx context.Context, tx *gorm.DB, q listQuery) (pageResponse[core.User], error) {
	query := tx.WithContext(ctx).Table("users")
	page, err := selectPage[core.User](query, q, "id,name,nickname,avatar,is_admin,can_create,disabled,must_change_password", "is_admin DESC,name,id")
	for i := range page.Items {
		page.Items[i].Avatar, _ = normalizeAvatar(page.Items[i].Avatar)
	}
	return page, err
}

func queryMembers(ctx context.Context, tx *gorm.DB, bookID string, q listQuery) (pageResponse[member], error) {
	// 所有者保存在 books，其他角色保存在 book_members。合并前分别限定文集。
	const source = `(
 SELECT u.id,u.name,u.nickname,'owner' AS member_role FROM users u
 JOIN books b ON b.owner_id=u.id
 LEFT JOIN space_members sm ON sm.space_id=b.space_id AND sm.user_id=u.id
 WHERE b.id=? AND u.disabled=0 AND (b.space_id=u.id OR sm.status='active')
 UNION ALL SELECT u.id,u.name,u.nickname,m.member_role FROM users u
 JOIN book_members m ON m.user_id=u.id JOIN books b ON b.id=m.book_id
 JOIN space_members sm ON sm.space_id=b.space_id AND sm.user_id=u.id AND sm.status='active'
 WHERE m.book_id=? AND u.disabled=0
 ) AS scoped_members`
	query := tx.WithContext(ctx).Table(source, bookID, bookID)
	return selectPage[member](query, q, "id,name,nickname,member_role", "(member_role='owner') DESC,name,id")
}

// 总数和明细基于同一授权查询与事务快照。字段和排序只接受上方的固定投影。
func selectPage[T any](query *gorm.DB, q listQuery, fields, order string) (pageResponse[T], error) {
	out := pageResponse[T]{Page: q.Page, PageSize: q.Size, Items: []T{}}
	if q.Keyword != "" {
		// LOCATE 按字面匹配，百分号、下划线和反斜线均不作为通配符。
		query = query.Where("(LOCATE(?, name) > 0 OR LOCATE(?, nickname) > 0)", q.Keyword, q.Keyword)
	}
	if q.Page > 0 {
		var total int64
		if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
			return out, err
		}
		out.Total = int(total)
		offset := int64(q.Page-1) * int64(q.Size)
		if offset >= total {
			return out, nil
		}
		query = query.Limit(q.Size).Offset(int(offset))
	}
	err := query.Select(fields).Order(order).Find(&out.Items).Error
	return out, err
}
