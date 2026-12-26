// Package share 管理分享链接和限定范围的发布版本访问。
package share

import "time"

// 管理 ID、链接凭据与访客凭据互不通用。记录只在仓储、业务层之间传递，不直接用于 JSON。
type linkRecord struct {
	SpaceID       string     `gorm:"-"`
	ID            string     `gorm:"column:id;primaryKey"`
	Token         string     `gorm:"column:token"`
	BookID        string     `gorm:"column:book_id"`
	NodeID        string     `gorm:"column:node_id"`
	CreatorID     string     `gorm:"column:creator_id"`
	Mode          string     `gorm:"column:mode"`
	PasswordHash  []byte     `gorm:"column:password_hash"`
	Fixed         bool       `gorm:"column:fixed"`
	AllowCopy     bool       `gorm:"column:allow_copy"`
	AllowDownload bool       `gorm:"column:allow_download"`
	AllowExport   bool       `gorm:"column:allow_export"`
	Revoked       bool       `gorm:"column:revoked"`
	ExpiresAt     *time.Time `gorm:"column:expires_at"`
	MaxVisits     int        `gorm:"column:max_visits"`
	Visits        int        `gorm:"column:visits"`
	CreatedAt     time.Time  `gorm:"column:created_at"`
}

func (linkRecord) TableName() string { return "share_links" }

type visitRecord struct {
	Digest    []byte    `gorm:"column:digest;primaryKey"`
	ShareID   string    `gorm:"column:share_id"`
	UserID    string    `gorm:"column:user_id"`
	ExpiresAt time.Time `gorm:"column:expires_at"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

func (visitRecord) TableName() string { return "share_visits" }

type versionRecord struct {
	ShareID string `gorm:"column:share_id;primaryKey"`
	NodeID  string `gorm:"column:node_id;primaryKey"`
	Version int    `gorm:"column:version"`
}

func (versionRecord) TableName() string { return "share_versions" }

type memberRecord struct {
	ShareID string `gorm:"column:share_id;primaryKey"`
	UserID  string `gorm:"column:user_id;primaryKey"`
}

func (memberRecord) TableName() string { return "share_members" }
