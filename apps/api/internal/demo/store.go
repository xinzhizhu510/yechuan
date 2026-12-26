package demo

import (
	"context"

	"gorm.io/gorm"
)

// Store 只读取公开的示例表，不能用于存放团队文档。
type Store struct{ DB *gorm.DB }

type sampleRecord struct {
	Document `gorm:"embedded"`
	Position int `gorm:"column:position"`
}

func (sampleRecord) TableName() string { return "demo_documents" }

func documents(ctx context.Context, db *gorm.DB) *gorm.DB {
	return db.WithContext(ctx).Model(&sampleRecord{}).Select("id,title,section,body").Order("position,id")
}

func (s Store) Ready(ctx context.Context) error {
	// 校验字段、排序列和读权限，单纯 Ping 不足以证明已运行迁移。
	rows, err := documents(ctx, s.DB).Limit(0).Rows()
	if err != nil {
		return err
	}
	return rows.Close()
}

func (s Store) List(ctx context.Context) ([]Document, error) { return List(ctx, s.DB) }

func List(ctx context.Context, db *gorm.DB) ([]Document, error) {
	docs := make([]Document, 0)
	err := documents(ctx, db).Find(&docs).Error
	return docs, err
}
