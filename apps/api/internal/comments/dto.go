package comments

import "time"

type anchorInput struct {
	Start *int   `json:"start"`
	End   *int   `json:"end"`
	Quote string `json:"quote"`
}

type createRequest struct {
	DocumentVersion int          `json:"documentVersion"`
	Scope           string       `json:"scope"`
	Content         string       `json:"content"`
	Anchor          *anchorInput `json:"anchor"`
}

type replyRequest struct {
	Version int    `json:"version"`
	Content string `json:"content"`
}

type stateRequest struct {
	Version int `json:"version"`
}

type selection struct {
	Start int    `json:"start"`
	End   int    `json:"end"`
	Quote string `json:"quote"`
}

type thread struct {
	ID              string     `json:"id"`
	AuthorID        string     `json:"authorId"`
	AuthorName      string     `json:"authorName"`
	Content         string     `json:"content"`
	Scope           string     `json:"scope"`
	DocumentVersion int        `json:"documentVersion"`
	Anchor          *selection `json:"anchor"`
	State           string     `json:"state"`
	Version         int        `json:"version"`
	ReplyCount      int        `json:"replyCount"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
	ResolvedAt      *time.Time `json:"resolvedAt"`
	ResolvedByID    string     `json:"resolvedById"`
	ResolvedByName  string     `json:"resolvedByName"`
}

type reply struct {
	ID         string    `json:"id"`
	AuthorID   string    `json:"authorId"`
	AuthorName string    `json:"authorName"`
	Content    string    `json:"content"`
	CreatedAt  time.Time `json:"createdAt"`
}

type replyResult struct {
	Thread thread `json:"thread"`
	Reply  reply  `json:"reply"`
}

type page[T any] struct {
	Items    []T   `json:"items"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"pageSize"`
}

func (row threadView) value() thread {
	r := row.Record
	t := thread{ID: r.ID, AuthorID: r.AuthorID, AuthorName: row.AuthorName, Content: r.Content,
		DocumentVersion: r.DocumentVersion, Scope: r.Scope, State: r.State, Version: r.Version, ReplyCount: r.ReplyCount,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, ResolvedAt: r.ResolvedAt, ResolvedByName: row.ResolvedByName}
	if r.AnchorStart != nil && r.AnchorEnd != nil {
		t.Anchor = &selection{Start: *r.AnchorStart, End: *r.AnchorEnd, Quote: r.Quote}
	}
	if r.ResolvedBy != nil {
		t.ResolvedByID = *r.ResolvedBy
	}
	return t
}

func (row replyView) value() reply {
	r := row.Record
	return reply{ID: r.ID, AuthorID: r.AuthorID, AuthorName: row.AuthorName, Content: r.Content, CreatedAt: r.CreatedAt}
}
