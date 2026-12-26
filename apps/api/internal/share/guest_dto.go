package share

import "time"

type openRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}
type readRequest struct {
	AccessToken string `json:"accessToken"`
	NodeID      string `json:"nodeId"`
	AssetID     string `json:"assetId"`
	Version     int    `json:"version"`
}
type guestTree struct {
	AccessToken   string      `json:"accessToken"`
	ExpiresAt     time.Time   `json:"expiresAt"`
	BookName      string      `json:"bookName"`
	Single        bool        `json:"single"`
	Fixed         bool        `json:"fixed"`
	AllowCopy     bool        `json:"allowCopy"`
	AllowDownload bool        `json:"allowDownload"`
	AllowExport   bool        `json:"allowExport"`
	Items         []guestItem `json:"items"`
}
type guestItem struct {
	ID       string `json:"id"`
	ParentID string `json:"parentId"`
	Kind     string `json:"kind"`
	Title    string `json:"title"`
	Version  int    `json:"version"`
}
type guestDocument struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
	Title   string `json:"title"`
	Body    string `json:"body"`
}
