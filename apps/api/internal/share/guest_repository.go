package share

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"yechuan/internal/core"
	"yechuan/internal/storage"
	"yechuan/internal/team"
)

type guestRepository struct {
	tx *gorm.DB
}

func guestLookup(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return notShared()
	}
	return err
}

func (r guestRepository) lookupLink(ctx context.Context, token string) (linkRecord, error) {
	var link linkRecord
	err := r.tx.WithContext(ctx).Where("token = ?", token).Take(&link).Error
	return link, guestLookup(err)
}
func (r guestRepository) lookupVisit(ctx context.Context, digest []byte) (visitRecord, error) {
	var v visitRecord
	err := r.tx.WithContext(ctx).Where("digest = ?", digest).Take(&v).Error
	return v, guestLookup(err)
}

// 与管理端保持一致的锁顺序。读文章、资源和导出均在同一事务中验证分享和文集。
// 已撤销、已删除或者管理者权限被收回的链接不能通过先前签发的凭据继续访问。
func (r guestRepository) lockLink(ctx context.Context, id string, opening bool) (linkRecord, string, error) {
	var ref struct {
		BookID string `gorm:"column:book_id"`
	}
	if err := r.tx.WithContext(ctx).Table("share_links").Select("book_id").Where("id = ?", id).Take(&ref).Error; err != nil {
		return linkRecord{}, "", guestLookup(err)
	}
	var b struct {
		Name    string `gorm:"column:name"`
		SpaceID string `gorm:"column:space_id"`
	}
	if err := r.tx.WithContext(ctx).Table("books").Select("name,space_id").Where("id = ? AND deleted=0", ref.BookID).Clauses(clause.Locking{Strength: clause.LockingStrengthShare}).Take(&b).Error; err != nil {
		return linkRecord{}, "", guestLookup(err)
	}
	strength := clause.LockingStrengthShare
	if opening {
		strength = clause.LockingStrengthUpdate
	}
	var link linkRecord
	err := r.tx.WithContext(ctx).Where("id = ? AND book_id = ? AND revoked=0", id, ref.BookID).
		Clauses(clause.Locking{Strength: strength}).Take(&link).Error
	if err != nil {
		return link, "", guestLookup(err)
	}
	// 访客没有工作区，会话或请求头不能替链接决定资源所属空间。
	link.SpaceID = b.SpaceID
	ctx = core.WithSpace(ctx, b.SpaceID)
	role, _, err := team.Access(ctx, r.tx, link.CreatorID, link.BookID, false)
	if err != nil {
		return link, "", err
	}
	if role != "owner" && role != "admin" {
		return link, "", notShared()
	}
	allowed, export, err := team.Sharing(ctx, r.tx, link.CreatorID, link.Mode == "members")
	if err != nil {
		return link, "", err
	}
	if !allowed {
		return link, "", notShared()
	}
	link.AllowExport = link.AllowExport && export
	return link, b.Name, nil
}

func (r guestRepository) isRecipient(ctx context.Context, link linkRecord, uid string) (bool, error) {
	var count int64
	allowed := team.SearchableBooks(core.WithSpace(ctx, link.SpaceID), r.tx, uid, link.BookID).Select("b.id")
	err := r.tx.WithContext(ctx).Table("share_members").
		Where("share_id=? AND user_id=? AND EXISTS (?)", link.ID, uid, allowed).Count(&count).Error
	return count == 1, err
}

func (r guestRepository) issue(ctx context.Context, link linkRecord, v visitRecord) error {
	update := r.tx.WithContext(ctx).Model(&linkRecord{}).Where("id=? AND revoked=0 AND (max_visits=0 OR visits<max_visits)", link.ID).
		Update("visits", gorm.Expr("visits+1"))
	if update.Error != nil {
		return update.Error
	}
	if update.RowsAffected != 1 {
		return limitReached()
	}
	return r.tx.WithContext(ctx).Create(&v).Error
}

type guestRow struct {
	ID       string `gorm:"column:id"`
	ParentID string `gorm:"column:parent_id"`
	Kind     string `gorm:"column:kind"`
	Version  int    `gorm:"column:version"`
	Title    string `gorm:"column:title"`
}

// 固定版本取自建链时的发布指针，任何时候都必须仍有发布版。只让不可见的父级 ID
// 参与服务端树提升，不查询其标题或正文。单篇禁止跨节点访问。
func (r guestRepository) scope(ctx context.Context, link linkRecord) *gorm.DB {
	q := r.tx.WithContext(ctx).Table("nodes AS n").Where("n.book_id=? AND n.trash_root=''", link.BookID)
	if link.NodeID != "" {
		q = q.Where("n.id=? AND n.kind='doc'", link.NodeID)
	}
	if link.Fixed {
		return q.Joins("LEFT JOIN share_versions AS f ON f.share_id=? AND f.node_id=n.id", link.ID).
			Joins("LEFT JOIN node_versions AS v ON n.published>0 AND v.node_id=n.id AND v.version=f.version")
	}
	return q.Joins("LEFT JOIN node_versions AS v ON v.node_id=n.id AND n.published>0 AND v.version=n.published")
}

func (r guestRepository) tree(ctx context.Context, link linkRecord) ([]guestRow, error) {
	rows := []guestRow{}
	err := r.scope(ctx, link).Select("n.id,n.parent_id,n.kind,COALESCE(v.version,0) AS version,COALESCE(v.title,'') AS title").
		Order("n.position,n.id").Find(&rows).Error
	return rows, err
}
func (r guestRepository) doc(ctx context.Context, link linkRecord, id string, body bool) (guestDocument, error) {
	var doc guestDocument
	fields := "n.id,v.title,v.version"
	if body {
		fields += ",v.body"
	}
	err := r.scope(ctx, link).Where("n.id=? AND n.kind='doc' AND v.version IS NOT NULL", id).Select(fields).Take(&doc).Error
	return doc, guestLookup(err)
}
func (r guestRepository) file(ctx context.Context, link linkRecord, doc guestDocument, assetID string) (core.File, error) {
	var file struct {
		Name      string `gorm:"column:name"`
		MediaType string `gorm:"column:media_type"`
		Content   []byte `gorm:"column:content"`
	}
	// 必须是所读快照的直接引用。不可借同文集的其它文档或同一篇的草稿取得资源。
	err := r.tx.WithContext(ctx).Table("version_assets AS va").
		Joins("JOIN assets AS a ON a.id=va.asset_id").
		Joins("JOIN nodes AS src ON src.id=a.node_id AND src.book_id=?", link.BookID).
		// 分享采用 READ COMMITTED，锁定当前资源直至完成云端读取，防止两次查询之间迁回 MySQL。
		Clauses(clause.Locking{Strength: "SHARE", Table: clause.Table{Name: "a"}}).
		Select("a.name,a.media_type,a.content").
		Where("va.node_id=? AND va.version=? AND va.asset_id=?", doc.ID, doc.Version, assetID).Take(&file).Error
	if err != nil {
		return core.File{}, guestLookup(err)
	}
	if !link.AllowDownload && !isInlineImage(file.MediaType) {
		return core.File{}, guestDenied()
	}
	if len(file.Content) == 0 {
		file.Content, err = storage.Read(ctx, r.tx, storage.Asset, assetID)
		if err != nil {
			return core.File{}, err
		}
	}
	return core.File{Name: file.Name, MediaType: file.MediaType, Data: file.Content}, nil
}
