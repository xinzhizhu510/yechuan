package library

import (
	"context"
	"errors"
	"slices"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"yechuan/internal/team"
)

func lockExternalRead(ctx context.Context, tx *gorm.DB, uid, book string) error {
	var row struct {
		ID string `gorm:"column:id"`
	}
	err := team.SearchableBooks(ctx, tx, uid, book).Select("b.id").
		Clauses(clause.Locking{Strength: clause.LockingStrengthShare, Table: clause.Table{Name: "b"}}).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return missing()
	}
	return err
}

type ExternalSnapshot struct {
	ID, Title, Body, Source string
	Version                 int
}

func (r repository) externalAssetLabels(ctx context.Context, ids []string, editor bool) ([]ExternalAsset, error) {
	var items []ExternalAsset
	err := r.visibleAssets(ctx, editor).Select("a.id, a.name, (a.media_type LIKE 'image/%') AS image").
		Where("a.id IN ?", ids).Order("a.id").Scan(&items).Error
	if err == nil && len(items) != len(ids) {
		return nil, missing()
	}
	return items, err
}

// Scan 先限定目录树及其可读版本，再逐行匹配。不在内存中保留所有文章。
func (b *ExternalBook) Scan(ctx context.Context, withBody bool, visit func(ExternalSnapshot)) error {
	ids := make([]string, 0, len(b.items))
	for _, n := range b.items {
		if n.Kind == "doc" {
			ids = append(ids, n.ID)
		}
	}
	r := b.s.repo
	fields := "n.id, v.version, v.title"
	if withBody {
		fields += ", v.body"
	}
	for group := range slices.Chunk(ids, 1000) {
		rows, err := r.tx.WithContext(ctx).Table("nodes AS n").Select(fields).
			Joins("JOIN node_versions AS v ON v.node_id=n.id AND (v.version=n.published OR (? AND v.version=n.version))", b.s.editor()).
			Where("n.book_id=? AND n.id IN ? AND n.trash_root='' AND n.kind='doc'", r.book, group).Rows()
		if err != nil {
			return err
		}
		for rows.Next() {
			if err = ctx.Err(); err != nil {
				break
			}
			var d ExternalSnapshot
			if withBody {
				err = rows.Scan(&d.ID, &d.Version, &d.Title, &d.Body)
			} else {
				err = rows.Scan(&d.ID, &d.Version, &d.Title)
			}
			if err != nil {
				break
			}
			d.Source = "draft"
			if d.Version == b.byID[d.ID].Published {
				d.Source = "published"
			}
			visit(d)
		}
		if closeErr := rows.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return err
		}
		if err = rows.Err(); err != nil {
			return err
		}
	}
	return nil
}
