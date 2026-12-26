package team

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"yechuan/internal/core"
)

type bookRecord struct {
	ID       string     `gorm:"column:id;primaryKey"`
	SpaceID  string     `gorm:"column:space_id"`
	OwnerID  string     `gorm:"column:owner_id"`
	Fields   bookFields `gorm:"embedded"`
	Archived bool       `gorm:"column:archived"`
	Deleted  bool       `gorm:"column:deleted"`
	Version  int        `gorm:"column:version"`
}

func (bookRecord) TableName() string { return "books" }

type preferenceRecord struct {
	BookID string     `gorm:"column:book_id;primaryKey"`
	UserID string     `gorm:"column:user_id;primaryKey"`
	Values preference `gorm:"embedded"`
}

func (preferenceRecord) TableName() string { return "book_preferences" }

// 权限和偏好属于当前查询用户，不是文集表字段。
type bookView struct {
	Book           bookRecord `gorm:"embedded"`
	Role           string     `gorm:"column:resolved_role"`
	ExternalShares int        `gorm:"column:external_shares"`
	Preferences    preference `gorm:"embedded"`
}

func (v bookView) value() book {
	return book{bookFields: v.Book.Fields, preference: v.Preferences, ID: v.Book.ID, Role: v.Role, ExternalShares: v.ExternalShares,
		Archived: v.Book.Archived, Deleted: v.Book.Deleted, Version: v.Book.Version}
}

// 列表和详情共用可见性条件。全员可见仅补充阅读权限，不授予任何写权限。
const bookColumns = `b.id,b.visibility,b.review,b.archived,b.deleted,b.version,
 CASE WHEN b.owner_id=? THEN 'owner' ELSE COALESCE(m.member_role,'reader') END AS resolved_role`

func scopedBooks(ctx context.Context, tx *gorm.DB, uid string) *gorm.DB {
	space := core.SpaceID(ctx, uid)
	query := tx.WithContext(ctx).Table("books AS b").
		Where("b.space_id=?", space).
		Joins("JOIN users AS actor ON actor.id=? AND actor.disabled=0", uid).
		Joins("LEFT JOIN book_members AS m ON m.book_id=b.id AND m.user_id=?", uid)
	if space == uid {
		return query.Where("b.owner_id=?", uid)
	}
	return query.Joins("JOIN spaces AS ws ON ws.id=b.space_id AND ws.status='active'").
		Joins("JOIN space_members AS sm ON sm.space_id=b.space_id AND sm.user_id=? AND sm.status='active'", uid).
		Where(`(b.owner_id=? OR (b.deleted=0 AND (b.visibility='team' OR (b.visibility='members' AND m.user_id IS NOT NULL))))`, uid)
}

// SearchableBooks 与工作台共享可见范围，搜索时所有角色均排除回收站。
// 检索节点和版本时将此查询作为授权子查询，避免按文集逐一鉴权。
func SearchableBooks(ctx context.Context, tx *gorm.DB, uid, bookID string) *gorm.DB {
	scope := scopedBooks(ctx, tx, uid).Where("b.deleted = 0")
	if bookID != "" {
		scope = scope.Where("b.id = ?", bookID)
	}
	return scope.Select(`b.id,b.name,b.description,b.version,
 (b.owner_id=? OR COALESCE(m.member_role IN ('admin','editor'),0)) AS can_edit`, uid)
}

func queryBooks(ctx context.Context, tx *gorm.DB, uid string) ([]book, error) {
	var rows []bookView
	err := scopedBooks(ctx, tx, uid).
		Select(bookColumns+`,b.name,b.description,
 IF(b.owner_id=? OR m.member_role='admin',(SELECT COUNT(*) FROM share_links l
 WHERE l.book_id=b.id AND l.revoked=0 AND l.mode<>'members'
 AND (l.expires_at IS NULL OR l.expires_at>UTC_TIMESTAMP()) AND (l.max_visits=0 OR l.visits<l.max_visits)),0) AS external_shares,
 COALESCE(p.group_name,'') AS group_name,COALESCE(p.pinned,0) AS pinned,
 COALESCE(p.starred,0) AS starred,COALESCE(p.sort_order,0) AS sort_order`, uid, uid).
		Joins("LEFT JOIN book_preferences AS p ON p.book_id=b.id AND p.user_id=?", uid).
		Order("COALESCE(p.pinned,0) DESC,COALESCE(p.sort_order,0),b.name,b.id").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	books := make([]book, len(rows))
	for i, row := range rows {
		books[i] = row.value()
	}
	return books, nil
}

func queryBook(ctx context.Context, tx *gorm.DB, uid, id string, lock bool) (book, error) {
	var row bookView
	query := scopedBooks(ctx, tx, uid).Select(bookColumns, uid).Where("b.id = ?", id)
	if lock {
		query = query.Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate, Table: clause.Table{Name: "b"}})
	}
	err := query.Take(&row).Error
	return row.value(), err
}

func storeBook(ctx context.Context, tx *gorm.DB, id, uid string, in bookFields) error {
	// 版本和删除、归档标记沿用既有表的默认值。
	row := bookRecord{ID: id, SpaceID: core.SpaceID(ctx, uid), OwnerID: uid, Fields: in}
	return tx.WithContext(ctx).Select("id", "space_id", "owner_id", "name", "description", "visibility", "review").Create(&row).Error
}

func setBookFields(ctx context.Context, tx *gorm.DB, id string, in bookFields) error {
	// 显式选择字段，允许清空简介、关闭审核。
	return tx.WithContext(ctx).Model(&bookRecord{}).Where("id = ?", id).
		Select("name", "description", "visibility", "review").Updates(bookRecord{Fields: in}).Error
}

func setArchived(ctx context.Context, tx *gorm.DB, id string, archived bool) error {
	return tx.WithContext(ctx).Model(&bookRecord{}).Where("id = ?", id).Update("archived", archived).Error
}

func setDeleted(ctx context.Context, tx *gorm.DB, id string, deleted bool) error {
	return tx.WithContext(ctx).Model(&bookRecord{}).Where("id = ?", id).Update("deleted", deleted).Error
}

func replaceOwner(ctx context.Context, tx *gorm.DB, id, target string) error {
	return tx.WithContext(ctx).Model(&bookRecord{}).Where("id = ?", id).Update("owner_id", target).Error
}

func incrementVersion(ctx context.Context, tx *gorm.DB, id string) error {
	result := tx.WithContext(ctx).Model(&bookRecord{}).Where("id = ?", id).UpdateColumn("version", gorm.Expr("version + 1"))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func putPreference(ctx context.Context, tx *gorm.DB, uid, id string, p preference) error {
	row := preferenceRecord{BookID: id, UserID: uid, Values: p}
	return tx.WithContext(ctx).Clauses(clause.OnConflict{
		DoUpdates: clause.AssignmentColumns([]string{"group_name", "pinned", "starred", "sort_order"}),
	}).Create(&row).Error
}
