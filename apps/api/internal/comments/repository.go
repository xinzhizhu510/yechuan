package comments

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
)

// 文集和节点来自当前请求的授权结果，不接受正文中指定的文档、作者或角色。
type repository struct {
	tx         *gorm.DB
	book, node string
	editor     bool
	doc        document
}

func (r *repository) loadDocument(ctx context.Context) error {
	q := r.tx.WithContext(ctx).Table("nodes").Select("version,published").
		Where("book_id=? AND id=? AND kind='doc' AND trash_root=''", r.book, r.node)
	if !r.editor {
		q = q.Where("published>0")
	}
	err := q.Take(&r.doc).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return missingDocument()
	}
	return err
}

// 只有提交选区时才读原文。调用者先校验文档版本，避免按任意版本探测内容。
func (r repository) snapshot(ctx context.Context, version int) (string, error) {
	var row struct {
		Body string `gorm:"column:body"`
	}
	err := r.tx.WithContext(ctx).Table("node_versions").Select("body").
		Where("node_id=? AND version=?", r.node, version).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", missingDocument()
	}
	return row.Body, err
}

// 详情和列表的统计复用相同的可见条件。即使草稿后来被发布，内部讨论仍不向读者开放。
func (r repository) visible(ctx context.Context) *gorm.DB {
	q := r.tx.WithContext(ctx).Table("comment_threads AS t").Where("t.node_id=?", r.node)
	if !r.editor {
		q = q.Where("t.scope=? AND t.document_version=?", published, r.doc.Published)
	}
	return q
}

func withNames(q *gorm.DB) *gorm.DB {
	return q.Select(`t.id,t.node_id,t.document_version,t.scope,t.author_id,t.content,t.anchor_start,t.anchor_end,t.quote_text,
        t.state,t.version,t.reply_count,t.created_at,t.updated_at,t.resolved_at,t.resolved_by,
        a.name AS author_name,COALESCE(u.name,'') AS resolved_by_name`).
		Joins("JOIN users AS a ON a.id=t.author_id").
		Joins("LEFT JOIN users AS u ON u.id=t.resolved_by")
}

func (r repository) get(ctx context.Context, id string) (threadView, error) {
	var row threadView
	err := withNames(r.visible(ctx)).Where("t.id=?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return row, missingThread()
	}
	return row, err
}

func (r repository) threads(ctx context.Context, filter listFilter) ([]threadView, int64, error) {
	q := r.visible(ctx)
	if filter.scope != "" {
		q = q.Where("t.scope=?", filter.scope)
	}
	if filter.state != "" {
		q = q.Where("t.state=?", filter.state)
	}
	if filter.documentVersion != 0 {
		q = q.Where("t.document_version=?", filter.documentVersion)
	}
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return nil, 0, err
	}
	var rows []threadView
	err := withNames(q).Order("t.updated_at DESC,t.id DESC").Offset(filter.offset()).Limit(filter.size).Find(&rows).Error
	return rows, count, err
}

// threadID 只取自当前事务已授权的讨论。回复数与回复写入同事务提交。
func (r repository) replies(ctx context.Context, threadID string, filter listFilter) ([]replyView, error) {
	var rows []replyView
	err := r.tx.WithContext(ctx).Table("comment_replies AS p").
		Select("p.id,p.thread_id,p.author_id,p.content,p.created_at,a.name AS author_name").
		Joins("JOIN users AS a ON a.id=p.author_id").Where("p.thread_id=?", threadID).
		Order("p.created_at,p.id").Offset(filter.offset()).Limit(filter.size).Find(&rows).Error
	return rows, err
}

func (r repository) insert(ctx context.Context, t threadRecord) error {
	return r.tx.WithContext(ctx).Create(&t).Error
}

func (r repository) insertReply(ctx context.Context, v replyRecord) error {
	return r.tx.WithContext(ctx).Create(&v).Error
}

// 所有写操作先取得文集锁，且只更新客户端所见讨论版本，防止并发回复和解决相互覆盖。
func (r repository) update(ctx context.Context, current threadRecord, action string, uid string, now time.Time) error {
	changes := map[string]any{"updated_at": now, "version": current.Version + 1}
	switch action {
	case addReply:
		changes["reply_count"] = current.ReplyCount + 1
	case resolve:
		changes["state"], changes["resolved_at"], changes["resolved_by"] = resolved, now, uid
	case reopen:
		changes["state"], changes["resolved_at"], changes["resolved_by"] = open, nil, nil
	default:
		return invalid("不支持此操作")
	}
	result := r.tx.WithContext(ctx).Model(&threadRecord{}).
		Where("node_id=? AND id=? AND version=? AND state=?", r.node, current.ID, current.Version, current.State).
		Updates(changes)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return conflict()
	}
	return nil
}
