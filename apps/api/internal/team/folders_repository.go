package team

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"yechuan/internal/core"
)

type folderRecord struct {
	ID      string  `gorm:"column:id;primaryKey"`
	SpaceID string  `gorm:"column:space_id"`
	UserID  string  `gorm:"column:user_id"`
	Name    string  `gorm:"column:name"`
	Text    string  `gorm:"column:query_text"`
	BookID  *string `gorm:"column:book_id"`
	Slot    int     `gorm:"column:slot"`
	Version int     `gorm:"column:version"`
}

func (folderRecord) TableName() string { return "search_folders" }

type folderSlot struct {
	Slot      int  `gorm:"column:slot"`
	NameTaken bool `gorm:"column:name_taken"`
}

func queryFolders(ctx context.Context, tx *gorm.DB, uid string) ([]folderView, error) {
	var items []folderView
	allowed := SearchableBooks(ctx, tx, uid, "").Select("b.id")
	err := tx.WithContext(ctx).Model(&folderRecord{}).
		Select("id,name,query_text,COALESCE(book_id,'') AS book_id,version").
		Where("space_id = ? AND user_id = ?", core.SpaceID(ctx, uid), uid).
		Where("(book_id IS NULL OR book_id IN (?))", allowed).
		Order("name,id").Find(&items).Error
	return items, err
}

// 仅核验查询范围，不修改文集。与检索一致，允许在归档文集中保存个人条件。
func lockSearchableBook(ctx context.Context, tx *gorm.DB, uid, bookID string) error {
	var row bookRecord
	return SearchableBooks(ctx, tx, uid, bookID).Select("b.id").
		Clauses(clause.Locking{Strength: clause.LockingStrengthShare}).Take(&row).Error
}

func folderSlots(ctx context.Context, tx *gorm.DB, uid, name string) ([]folderSlot, error) {
	var slots []folderSlot
	err := tx.WithContext(ctx).Model(&folderRecord{}).
		Select("slot, name = ? AS name_taken", name).
		Where("space_id = ? AND user_id = ?", core.SpaceID(ctx, uid), uid).Order("slot").Find(&slots).Error
	return slots, err
}

func lockFolder(ctx context.Context, tx *gorm.DB, uid, id string) (folderRecord, error) {
	var row folderRecord
	err := tx.WithContext(ctx).Select("version", "book_id").
		Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate}).
		Where("space_id = ? AND user_id = ? AND id = ?", core.SpaceID(ctx, uid), uid, id).Take(&row).Error
	return row, err
}

func folderValues(in folderFields) folderRecord {
	row := folderRecord{Name: in.Name, Text: in.Text}
	if in.BookID != "" {
		row.BookID = &in.BookID
	}
	return row
}

func storeFolder(ctx context.Context, tx *gorm.DB, uid, id string, slot int, in folderFields) error {
	row := folderValues(in)
	row.SpaceID = core.SpaceID(ctx, uid)
	row.UserID, row.ID, row.Slot, row.Version = uid, id, slot, 1
	return tx.WithContext(ctx).Create(&row).Error
}

func setFolderFields(ctx context.Context, tx *gorm.DB, uid, id string, in folderFields) error {
	row := folderValues(in)
	return tx.WithContext(ctx).Model(&folderRecord{}).Where("space_id = ? AND user_id = ? AND id = ?", core.SpaceID(ctx, uid), uid, id).
		Updates(map[string]any{"name": row.Name, "query_text": row.Text, "book_id": row.BookID, "version": gorm.Expr("version + 1")}).Error
}

func deleteFolder(ctx context.Context, tx *gorm.DB, uid, id string) error {
	return tx.WithContext(ctx).Where("space_id = ? AND user_id = ? AND id = ?", core.SpaceID(ctx, uid), uid, id).Delete(&folderRecord{}).Error
}
