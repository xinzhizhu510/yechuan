// Package connector 将外部助手的凭据和授权限制在签发账号可访问的资源内。
package connector

import "yechuan/internal/core"

type Target struct {
	SpaceID  string `json:"spaceId"`
	BookID   string `json:"bookId"`
	ParentID string `json:"parentId"`
}
type Location struct {
	Target
	SpaceName   string   `json:"spaceName"`
	BookName    string   `json:"bookName"`
	Path        string   `json:"path"`
	Role        string   `json:"role"`
	Archived    bool     `json:"archived"`
	Ancestors   []string `json:"ancestors"`
	Permissions []string `json:"permissions"`
}
type Rule struct {
	Project    string `json:"project"`
	Target     Target `json:"target"`
	TemplateID string `json:"templateId"`
}
type Template struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Body        string `json:"body"`
}
type Connection struct {
	locked      bool
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Client      string   `json:"client"`
	Status      string   `json:"status"`
	ExpiresAt   string   `json:"expiresAt"`
	LastUsedAt  string   `json:"lastUsedAt"`
	Version     int      `json:"version"`
	Scopes      []Target `json:"scopes"`
	Permissions []string `json:"permissions"`
	Destination Target   `json:"destination"`
	TemplateID  string   `json:"templateId"`
	Smart       bool     `json:"smart"`
	Rules       []Rule   `json:"rules"`
}
type Policy struct {
	Enabled        bool     `json:"enabled"`
	OpenAPI        bool     `json:"openApi"`
	Personal       bool     `json:"personal"`
	Teams          bool     `json:"teams"`
	MaxConnections int      `json:"maxConnections"`
	MaxDays        int      `json:"maxDays"`
	Rate           int      `json:"rate"`
	WriteRate      int      `json:"writeRate"`
	RetentionDays  int      `json:"retentionDays"`
	Version        int      `json:"version"`
	Permissions    []string `json:"permissions"`
	Users          []string `json:"users"`
	Books          []string `json:"books"`
}

type grantOverview struct {
	Connections []Connection `json:"connections"`
	Locations   []Location   `json:"locations"`
	Templates   []Template   `json:"templates"`
	Policy      Policy       `json:"policy"`
}
type grantInput struct {
	Action     string     `json:"action"`
	Connection Connection `json:"connection"`
	Template   Template   `json:"template"`
	Days       int        `json:"days"`
}
type grantResult struct {
	Token      string      `json:"token,omitempty"`
	Connection *Connection `json:"connection,omitempty"`
}
type grantAdminInput struct {
	Action  string `json:"action"`
	Policy  Policy `json:"policy"`
	ID      string `json:"id"`
	Version int    `json:"version"`
}
type grantSummary struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	User        string   `json:"user"`
	Status      string   `json:"status"`
	Version     int      `json:"version"`
	Permissions []string `json:"permissions"`
	LastUsedAt  string   `json:"lastUsedAt"`
}
type grantAdminView struct {
	Policy Policy         `json:"policy"`
	Grants []grantSummary `json:"grants"`
	Total  int64          `json:"total"`
}
type grantPage struct {
	Items    []grantSummary `json:"items"`
	Total    int64          `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"pageSize"`
}

func grantDenied() error {
	return core.Error(403, "connector_forbidden", "当前账号或连接无权执行该操作")
}
func grantConflict() error {
	return core.Error(409, "connector_conflict", "授权信息已改变，请重新加载后核对")
}
func grantInvalid(msg string) error { return core.Error(400, "invalid_connector", msg) }
func grantUntrusted() error {
	return core.Error(401, "invalid_connector_token", "访问令牌无效、已停用或已过期，请检查页川连接")
}
