package library

// 只有显式传入空字符串才表示删除，漏传 replace 或传 null 一律拒绝。
type replacement struct {
	Find    string  `json:"find"`
	Replace *string `json:"replace"`
	Scope   string  `json:"scope"`
}

type previewRequest struct {
	replacement
	BookIDs  []string `json:"bookIds"`
	Page     int      `json:"page"`
	PageSize int      `json:"pageSize"`
}

type applyRequest struct {
	replacement
	BookID    string `json:"bookId"`
	NodeID    string `json:"nodeId"`
	Version   int    `json:"version"`
	Confirmed bool   `json:"confirmed"`
	Token     string `json:"token"`
}

type applyResult struct {
	Version int `json:"version"`
	Count   int `json:"count"`
}

type previewResult struct {
	Items    []previewItem `json:"items"`
	Page     int           `json:"page"`
	PageSize int           `json:"pageSize"`
	Total    int           `json:"total"`
}

type previewItem struct {
	BookID   string       `json:"bookId"`
	BookName string       `json:"bookName"`
	NodeID   string       `json:"nodeId"`
	Version  int          `json:"version"`
	Title    string       `json:"title"`
	Count    int          `json:"count"`
	Changes  []lineChange `json:"changes"`
	Token    string       `json:"token,omitempty"`
	Blocked  string       `json:"blocked,omitempty"`
}

type lineChange struct {
	Field  string `json:"field"`
	Line   int    `json:"line"`
	Before string `json:"before"`
	After  string `json:"after"`
}
