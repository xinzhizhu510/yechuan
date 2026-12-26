package comments

import "time"

const (
	internal  = "internal"
	published = "published"
	open      = "open"
	resolved  = "resolved"
)

type document struct {
	Version   int `gorm:"column:version"`
	Published int `gorm:"column:published"`
}

type threadRecord struct {
	ID              string     `gorm:"column:id;primaryKey"`
	NodeID          string     `gorm:"column:node_id"`
	DocumentVersion int        `gorm:"column:document_version"`
	Scope           string     `gorm:"column:scope"`
	AuthorID        string     `gorm:"column:author_id"`
	Content         string     `gorm:"column:content"`
	AnchorStart     *int       `gorm:"column:anchor_start"`
	AnchorEnd       *int       `gorm:"column:anchor_end"`
	Quote           string     `gorm:"column:quote_text"`
	State           string     `gorm:"column:state"`
	Version         int        `gorm:"column:version"`
	ReplyCount      int        `gorm:"column:reply_count"`
	CreatedAt       time.Time  `gorm:"column:created_at;autoCreateTime:false"`
	UpdatedAt       time.Time  `gorm:"column:updated_at;autoUpdateTime:false"`
	ResolvedBy      *string    `gorm:"column:resolved_by"`
	ResolvedAt      *time.Time `gorm:"column:resolved_at"`
}

func (threadRecord) TableName() string { return "comment_threads" }

type threadView struct {
	Record         threadRecord `gorm:"embedded"`
	AuthorName     string       `gorm:"column:author_name"`
	ResolvedByName string       `gorm:"column:resolved_by_name"`
}

type replyRecord struct {
	ID        string    `gorm:"column:id;primaryKey"`
	ThreadID  string    `gorm:"column:thread_id"`
	AuthorID  string    `gorm:"column:author_id"`
	Content   string    `gorm:"column:content"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime:false"`
}

func (replyRecord) TableName() string { return "comment_replies" }

type replyView struct {
	Record     replyRecord `gorm:"embedded"`
	AuthorName string      `gorm:"column:author_name"`
}
