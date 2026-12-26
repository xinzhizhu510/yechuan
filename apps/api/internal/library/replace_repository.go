package library

import (
	"context"

	"gorm.io/gorm"

	"yechuan/internal/team"
)

// 跨文集预览只读当前可编辑快照。写入仍经由单本文集的 service 重新鉴权和加锁。
type previewRow struct {
	BookID   string `gorm:"column:book_id"`
	BookName string `gorm:"column:book_name"`
	NodeID   string `gorm:"column:node_id"`
	Version  int    `gorm:"column:version"`
	Title    string `gorm:"column:title"`
	Body     string `gorm:"column:body"`
	Total    int    `gorm:"column:hit_count"`
}

func replacementPage(ctx context.Context, tx *gorm.DB, uid string, in previewRequest) ([]previewRow, int, error) {
	allowed := team.SearchableBooks(ctx, tx, uid, "").Where("b.archived=0")
	if len(in.BookIDs) > 0 {
		allowed = allowed.Where("b.id IN ?", in.BookIDs)
		var count int64
		if err := tx.WithContext(ctx).Table("(?) AS allowed", allowed).Where("can_edit=1").Count(&count).Error; err != nil {
			return nil, 0, err
		}
		if count != int64(len(in.BookIDs)) {
			return nil, 0, forbidden()
		}
	}

	// POST 事务为 READ COMMITTED。权限、分页与总数放在同一条查询中，
	// 窗口只排序标识符和名称，避免把所有命中的大段正文带入临时表。
	matches := tx.WithContext(ctx).Table("nodes AS n").
		Joins("JOIN (?) AS b ON b.id=n.book_id AND b.can_edit=1", allowed).
		Joins("JOIN node_versions AS v ON v.node_id=n.id AND v.version=n.version").
		Where("n.trash_root='' AND n.kind='doc'").
		Select(`n.book_id, b.name AS book_name, n.id AS node_id, n.version,
      COUNT(*) OVER () AS hit_count, ROW_NUMBER() OVER (ORDER BY b.name,n.book_id,n.id) AS row_num`)

	// 使用二进制字面匹配，与 Go strings.ReplaceAll 的大小写和非通配符语义一致。
	const title = "LOCATE(CAST(? AS BINARY), CAST(v.title AS BINARY))>0"
	const body = "LOCATE(CAST(? AS BINARY), CAST(v.body AS BINARY))>0"
	switch in.Scope {
	case "title":
		matches = matches.Where(title, in.Find)
	case "body":
		matches = matches.Where(body, in.Find)
	case "all":
		matches = matches.Where("("+title+" OR "+body+")", in.Find, in.Find)
	}
	offset := int64(in.Page-1) * int64(in.PageSize)
	var rows []previewRow
	// 越界页仍取首行的总数，连接快照时排除该占位行。
	err := tx.WithContext(ctx).Table("(?) AS p", matches).
		Select("p.book_id,p.book_name,p.node_id,p.version,p.hit_count,v.title,v.body").
		Joins("LEFT JOIN node_versions AS v ON v.node_id=p.node_id AND v.version=p.version AND p.row_num>?", offset).
		Where("p.row_num BETWEEN ? AND ? OR (p.row_num=1 AND p.hit_count<=?)", offset+1, offset+int64(in.PageSize), offset).
		Order("p.row_num").Find(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, 0, err
	}
	if int64(rows[0].Total) <= offset {
		return nil, rows[0].Total, nil
	}
	return rows, rows[0].Total, nil
}
