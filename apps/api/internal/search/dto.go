// Package search 在当前用户可访问的文集及文档快照中查找内容。
package search

type response struct {
	Items    []hit `json:"items"`
	Total    int   `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"pageSize"`
}

type hit struct {
	BookID   string   `json:"bookId"`
	BookName string   `json:"bookName"`
	NodeID   string   `json:"nodeId"`
	Kind     string   `json:"kind"`
	Title    string   `json:"title"`
	Path     []string `json:"path"`
	Matches  []match  `json:"matches"`
}

type match struct {
	Mode       string   `json:"mode"`
	Highlights []string `json:"highlights"`
	Source     string   `json:"source"`
	Version    int      `json:"version"`
	Field      string   `json:"field"`
	Title      string   `json:"title"`
	Snippet    string   `json:"snippet"`
	Line       int      `json:"line"`
}
