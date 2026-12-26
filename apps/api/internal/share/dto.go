package share

import "time"

type createRequest struct {
	NodeID            *string    `json:"nodeId"`
	ExpectedPublished *int       `json:"expectedPublished"`
	Mode              string     `json:"mode"`
	Password          string     `json:"password"`
	MemberNames       []string   `json:"memberNames"`
	Fixed             bool       `json:"fixed"`
	AllowCopy         bool       `json:"allowCopy"`
	AllowDownload     bool       `json:"allowDownload"`
	AllowExport       bool       `json:"allowExport"`
	ExpiresAt         *time.Time `json:"expiresAt"`
	MaxVisits         int        `json:"maxVisits"`
}

type createdLink struct {
	ID    string `json:"id"`
	Token string `json:"token"`
}

type revokedLink struct {
	ID string `json:"id"`
}

type linkSummary struct {
	ID            string     `json:"id"`
	Token         string     `json:"token"`
	NodeID        string     `json:"nodeId"`
	Title         string     `json:"title"`
	Mode          string     `json:"mode"`
	MemberNames   []string   `json:"memberNames"`
	Fixed         bool       `json:"fixed"`
	Version       int        `json:"version"`
	AllowCopy     bool       `json:"allowCopy"`
	AllowDownload bool       `json:"allowDownload"`
	AllowExport   bool       `json:"allowExport"`
	ExpiresAt     *time.Time `json:"expiresAt"`
	MaxVisits     int        `json:"maxVisits"`
	Visits        int        `json:"visits"`
	CreatedAt     time.Time  `json:"createdAt"`
	Creator       string     `json:"creator"`
	Status        string     `json:"status"`
}

type visitSummary struct {
	Visitor   string    `json:"visitor" gorm:"column:visitor"`
	CreatedAt time.Time `json:"createdAt" gorm:"column:created_at"`
}

type pageResult[T any] struct {
	Items    []T `json:"items"`
	Total    int `json:"total"`
	Page     int `json:"page"`
	PageSize int `json:"pageSize"`
}
