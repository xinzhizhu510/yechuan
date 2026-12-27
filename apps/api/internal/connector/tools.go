package connector

// Request 只允许操作授权内的文集。操作号独立于协议请求 ID。
type Request struct {
	SpaceID     string   `json:"spaceId,omitempty"`
	BookID      string   `json:"bookId,omitempty"`
	ParentID    string   `json:"parentId,omitempty"`
	NodeID      string   `json:"nodeId,omitempty"`
	Title       string   `json:"title,omitempty"`
	Body        string   `json:"body,omitempty"`
	Query       string   `json:"query,omitempty"`
	OperationID string   `json:"operationId,omitempty"`
	Project     string   `json:"project,omitempty"`
	Duplicate   string   `json:"duplicate,omitempty"`
	Version     int      `json:"version,omitempty"`
	AssetIDs    []string `json:"assetIds,omitempty"`
	Name        string   `json:"name,omitempty"`
	Data        string   `json:"data,omitempty"`
}
type Asset struct {
	Name string
	Data string
}
type Result struct {
	State       string `json:"state"`
	NodeID      string `json:"nodeId,omitempty"`
	Title       string `json:"title,omitempty"`
	Body        string `json:"body,omitempty"`
	BeforeTitle string `json:"-"`
	BeforeBody  string `json:"-"`
	Action      string `json:"action,omitempty"`
	Version     int    `json:"version,omitempty"`
	Published   int    `json:"published,omitempty"`
	Pending     int    `json:"pending,omitempty"`
	Redactions  int    `json:"redactions,omitempty"`
	Data        any    `json:"data,omitempty"`
	OperationID string `json:"operationId,omitempty"`
	URL         string `json:"url,omitempty"`
	SpaceID     string `json:"spaceId,omitempty"`
	BookID      string `json:"bookId,omitempty"`
	Team        bool   `json:"team,omitempty"`
}
