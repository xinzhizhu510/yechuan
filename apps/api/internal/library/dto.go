package library

import "time"

type node struct {
	ID        string `json:"id"`
	ParentID  string `json:"parentId"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Position  int    `json:"position"`
	Version   int    `json:"version"`
	Published int    `json:"published"`
	Pending   int    `json:"pending"`
	Withdrawn bool   `json:"withdrawn"`
	TrashRoot string `json:"trashRoot"`
	Deleted   bool   `json:"deleted"`
	Starred   bool   `json:"starred"`
}

type document struct {
	node
	Body string `json:"body"`
}

type revision struct {
	Version   int       `json:"version"`
	Title     string    `json:"title"`
	Author    string    `json:"author"`
	CreatedAt time.Time `json:"createdAt"`
}

type newNode struct {
	ParentID string `json:"parentId"`
	Kind     string `json:"kind"`
	Title    string `json:"title"`
	Body     string `json:"body"`
}

type mutation struct {
	Action   string  `json:"action"`
	Version  int     `json:"version"`
	Target   int     `json:"targetVersion"`
	Title    string  `json:"title"`
	Body     *string `json:"body"`
	ParentID *string `json:"parentId"`
	Starred  *bool   `json:"starred"`
}

type nodeResult struct {
	ID      string `json:"id"`
	Version int    `json:"version,omitempty"`
}

type uploadRequest struct {
	Name string `json:"name"`
	Data string `json:"data"`
}

type uploadResult struct {
	URL   string `json:"url"`
	Name  string `json:"name"`
	Image bool   `json:"image"`
}
