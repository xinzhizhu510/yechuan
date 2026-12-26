package team

import "yechuan/internal/core"

type sessionResponse struct {
	Registration string     `json:"registration,omitempty"`
	Setup        bool       `json:"setup"`
	User         *core.User `json:"user"`
}

type loginRequest struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}

type setupRequest struct {
	loginRequest
	Code         string `json:"code"`
	Registration string `json:"registration"`
}

type createUserRequest struct {
	Name      string `json:"name"`
	Password  string `json:"password"`
	CanCreate bool   `json:"canCreate"`
}

type creatorRequest struct {
	CanCreate *bool `json:"canCreate"`
}

type memberRequest struct {
	ExpectNew bool   `json:"expectNew"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	Version   int    `json:"version"`
}

type member struct {
	Nickname string `json:"nickname" gorm:"column:nickname"`
	ID       string `json:"id" gorm:"column:id"`
	Name     string `json:"name" gorm:"column:name"`
	Role     string `json:"role" gorm:"column:member_role"`
}

type listQuery struct {
	Page, Size int
	Keyword    string
}

type pageResponse[T any] struct {
	Items    []T `json:"items"`
	Total    int `json:"total"`
	Page     int `json:"page"`
	PageSize int `json:"pageSize"`
}

type bookCreated struct {
	ID string `json:"id"`
}

type folderFields struct {
	Name   string `json:"name"`
	Text   string `json:"text"`
	BookID string `json:"bookId"`
}

type folderChange struct {
	Action  string `json:"action"`
	Version int    `json:"version"`
	folderFields
}

type folderView struct {
	ID      string `json:"id" gorm:"column:id"`
	Name    string `json:"name" gorm:"column:name"`
	Text    string `json:"text" gorm:"column:query_text"`
	BookID  string `json:"bookId" gorm:"column:book_id"`
	Version int    `json:"version" gorm:"column:version"`
}

type folderResult struct {
	ID string `json:"id"`
}

type bookFields struct {
	Name        string `json:"name" gorm:"column:name"`
	Description string `json:"description" gorm:"column:description"`
	Visibility  string `json:"visibility" gorm:"column:visibility"`
	Review      bool   `json:"review" gorm:"column:review"`
}

type preference struct {
	Group    string `json:"group" gorm:"column:group_name"`
	Pinned   bool   `json:"pinned" gorm:"column:pinned"`
	Starred  bool   `json:"starred" gorm:"column:starred"`
	Position int    `json:"position" gorm:"column:sort_order"`
}

type book struct {
	ExternalShares int `json:"externalShares"`
	bookFields
	preference
	ID       string `json:"id"`
	Role     string `json:"role"`
	Archived bool   `json:"archived"`
	Deleted  bool   `json:"deleted"`
	Version  int    `json:"version"`
}

type change struct {
	Action  string `json:"action"`
	Version int    `json:"version"`
	bookFields
	preference
}
