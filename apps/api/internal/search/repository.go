package search

import (
	"context"
	"slices"
	"strings"

	"gorm.io/gorm"

	"yechuan/internal/team"
)

type repository struct {
	tx     *gorm.DB
	userID string
}

type book struct {
	ID          string `gorm:"column:id"`
	Name        string `gorm:"column:name"`
	Description string `gorm:"column:description"`
	Version     int    `gorm:"column:version"`
}

type node struct {
	ID             string `gorm:"column:id"`
	BookID         string `gorm:"column:book_id"`
	ParentID       string `gorm:"column:parent_id"`
	Kind           string `gorm:"column:kind"`
	Published      int    `gorm:"column:published"`
	PublishedTitle string `gorm:"column:published_title"`
	Draft          int    `gorm:"column:draft"`
	DraftTitle     string `gorm:"column:draft_title"`
}

func (r repository) books(ctx context.Context, q query) ([]book, error) {
	var items []book
	err := team.SearchableBooks(ctx, r.tx, r.userID, q.bookID).Find(&items).Error
	return items, err
}

func (r repository) visible(ctx context.Context, q query) *gorm.DB {
	books := team.SearchableBooks(ctx, r.tx, r.userID, q.bookID)
	return r.tx.WithContext(ctx).Table("nodes AS n").
		Joins("JOIN (?) AS scoped_books ON scoped_books.id = n.book_id", books).
		Where("n.trash_root = ''")
}

const draftCondition = "scoped_books.can_edit = 1 AND n.version <> n.published"

// 保留未发布节点的父指针以便向上穿透，但只有可读的快照才能连接到标题和版本号。
func (r repository) nodes(ctx context.Context, q query) ([]node, error) {
	var items []node
	err := r.visible(ctx, q).
		Select(`n.id,n.book_id,n.parent_id,n.kind,
   COALESCE(p.version,0) AS published,COALESCE(p.title,'') AS published_title,
   COALESCE(d.version,0) AS draft,COALESCE(d.title,'') AS draft_title`).
		Joins("LEFT JOIN node_versions AS p ON p.node_id = n.id AND p.version = n.published").
		Joins("LEFT JOIN node_versions AS d ON d.node_id = n.id AND d.version = n.version AND "+draftCondition+" AND ?", q.source != "published").
		Find(&items).Error
	return items, err
}

type versionKey struct {
	nodeID  string
	version int
}

// 标题和路径搜索不读正文。全文检索先限制到可见快照，用 LOCATE 预筛而不把 % 和 _ 当作通配符。
// 逐行消费命中的正文，只在内存保留命中词及短摘要，不读取历史版本或向前端下发原文。
func (r repository) bodies(ctx context.Context, q query) (map[versionKey]evidence, error) {
	db := r.visible(ctx, q).Select("n.id,v.version,v.body").
		Joins("JOIN node_versions AS v ON v.node_id=n.id AND (v.version=n.published OR (" + draftCondition + " AND v.version=n.version))").
		Where("n.kind='doc'")
	switch q.source {
	case "published":
		db = db.Where("v.version = n.published")
	case "draft":
		db = db.Where("v.version <> n.published")
	}
	// LOCATE 无法识别中文对应的拼音和拼写差异，启用扩展匹配时必须保留所有可见候选。
	expanded := slices.ContainsFunc(q.terms, func(t term) bool { return t.pinyin || t.fuzzy })
	if !expanded && len(q.terms) <= 6 {
		parts := make([]string, len(q.terms))
		args := make([]any, len(q.terms))
		for i, t := range q.terms {
			parts[i] = "LOCATE(?, LOWER(v.body)) > 0"
			args[i] = t.text
		}
		db = db.Where("("+strings.Join(parts, " OR ")+")", args...)
	}
	rows, err := db.Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	results := make(map[versionKey]evidence)
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var k versionKey
		var body string
		if err := rows.Scan(&k.nodeID, &k.version, &body); err != nil {
			return nil, err
		}
		if e := q.inspect(body, true); e.found != nil {
			results[k] = e
		}
	}
	return results, rows.Err()
}
