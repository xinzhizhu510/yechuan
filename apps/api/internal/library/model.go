package library

import "time"

// 持久化模型只描述既有表。快照与资源时间由 MySQL 生成，建表使用独立的迁移命令。
type nodeRecord struct {
	ID        string `gorm:"column:id;primaryKey"`
	BookID    string `gorm:"column:book_id"`
	ParentID  string `gorm:"column:parent_id"`
	Kind      string `gorm:"column:kind"`
	Position  int    `gorm:"column:position"`
	Version   int    `gorm:"column:version"`
	Published int    `gorm:"column:published"`
	Pending   int    `gorm:"column:pending"`
	Withdrawn bool   `gorm:"column:withdrawn"`
	TrashRoot string `gorm:"column:trash_root"`
}

func (nodeRecord) TableName() string { return "nodes" }

type versionRecord struct {
	NodeID    string    `gorm:"column:node_id;primaryKey"`
	Version   int       `gorm:"column:version;primaryKey;autoIncrement:false"`
	Title     string    `gorm:"column:title"`
	Body      string    `gorm:"column:body"`
	AuthorID  string    `gorm:"column:author_id"`
	CreatedAt time.Time `gorm:"column:created_at;->"`
}

func (versionRecord) TableName() string { return "node_versions" }

type starRecord struct {
	UserID string `gorm:"column:user_id;primaryKey"`
	NodeID string `gorm:"column:node_id;primaryKey"`
}

func (starRecord) TableName() string { return "node_stars" }

type assetRecord struct {
	ID        string    `gorm:"column:id;primaryKey"`
	NodeID    string    `gorm:"column:node_id"`
	AuthorID  string    `gorm:"column:author_id"`
	Name      string    `gorm:"column:name"`
	MediaType string    `gorm:"column:media_type"`
	Content   []byte    `gorm:"column:content"`
	CreatedAt time.Time `gorm:"column:created_at;->"`
}

func (assetRecord) TableName() string { return "assets" }

type versionAssetRecord struct {
	NodeID  string `gorm:"column:node_id;primaryKey"`
	Version int    `gorm:"column:version;primaryKey;autoIncrement:false"`
	AssetID string `gorm:"column:asset_id;primaryKey"`
}

func (versionAssetRecord) TableName() string { return "version_assets" }
