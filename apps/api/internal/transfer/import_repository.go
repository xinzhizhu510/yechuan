package transfer

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"gorm.io/gorm"
	"yechuan/internal/storage"
	"yechuan/internal/team"
)

type importRecord struct {
	BookID string `gorm:"column:book_id;primaryKey"`
	UserID string `gorm:"column:user_id"`
	Report []byte `gorm:"column:report"`
}

func (importRecord) TableName() string { return "book_imports" }

type importPart struct {
	BookID  string `gorm:"column:book_id;primaryKey"`
	Number  int    `gorm:"column:part_number;primaryKey;autoIncrement:false"`
	Content []byte `gorm:"column:content"`
}

func (importPart) TableName() string { return "book_import_parts" }

type importRepository struct {
	db  *gorm.DB
	uid string
}

func (r importRepository) names(ctx context.Context) (map[string]bool, error) {
	var names []string
	err := team.SearchableBooks(ctx, r.db, r.uid, "").Select("b.name").Pluck("b.name", &names).Error
	taken := map[string]bool{}
	for _, name := range names {
		taken[strings.ToLower(name)] = true
	}
	return taken, err
}

func (r importRepository) used(ctx context.Context, id string) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&importRecord{}).Where("book_id=? AND user_id=?", id, r.uid).Count(&count).Error
	return count > 0, err
}

func (r importRepository) save(ctx context.Context, summary report, data []byte) error {
	details, err := json.Marshal(summary)
	if err != nil {
		return err
	}
	if len(details) > 12<<20 {
		return archiveLimit("报告过大，请拆分文集")
	}
	if err := r.db.WithContext(ctx).Create(&importRecord{BookID: summary.BookID, UserID: r.uid, Report: details}).Error; err != nil {
		return err
	}
	remote, err := storage.Stage(ctx, r.db, storage.Import, summary.BookID, data)
	if err != nil || remote {
		return err
	}
	// 分段保存原件，避免 MySQL 单包以及备份恢复时十六进制展开的大小限制。
	const partSize = 4 << 20
	for i := 0; i < len(data); i += partSize {
		part := importPart{BookID: summary.BookID, Number: i / partSize, Content: data[i:min(i+partSize, len(data))]}
		if err := r.db.WithContext(ctx).Create(&part).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r importRepository) report(ctx context.Context, id string) (*report, error) {
	var row importRecord
	err := r.db.WithContext(ctx).Where("user_id=? AND book_id=?", r.uid, id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var result report
	if err = json.Unmarshal(row.Report, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (r importRepository) source(ctx context.Context, id string) ([]byte, error) {
	var parts []importPart
	err := r.db.WithContext(ctx).Table("book_import_parts AS p").Select("p.part_number,p.content").
		Joins("JOIN book_imports AS i ON i.book_id=p.book_id AND i.user_id=?", r.uid).
		Where("p.book_id=?", id).Order("p.part_number").Find(&parts).Error
	if err != nil {
		return nil, err
	}
	if len(parts) == 0 {
		// history 已按所有者和原导入人核对本次报告，COS 原件没有 MySQL 分段。
		return storage.Read(ctx, r.db, storage.Import, id)
	}
	var data []byte
	for _, p := range parts {
		data = append(data, p.Content...)
	}
	return data, nil
}
