package search

import (
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"yechuan/internal/core"
	"yechuan/internal/team"
)

func Register(api *gin.RouterGroup, db *gorm.DB) {
	protected := core.Protected(db, team.CurrentUser)
	core.GET(api, "/search", protected(func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
		q, err := parseQuery(c.Request.URL.RawQuery)
		if err != nil {
			return nil, err
		}
		return search(c.Request.Context(), repository{tx: tx, userID: u.ID}, q)
	}))
}

func invalid(reason string) error { return core.Error(400, "invalid_search", reason) }

func parseQuery(raw string) (query, error) {
	params, err := url.ParseQuery(raw)
	if err != nil {
		return query{}, invalid("请检查搜索参数")
	}
	for key, values := range params {
		if len(values) != 1 || !slices.Contains([]string{"q", "page", "pageSize", "bookId", "kind", "scope", "source", "mode"}, key) {
			return query{}, invalid("请检查搜索参数是否正确或重复")
		}
	}
	input := params.Get("q")
	if !utf8.ValidString(input) || strings.ContainsRune(input, 0) || utf8.RuneCountInString(input) > 128 {
		return query{}, invalid("请使用 1 至 128 个字符的搜索词")
	}
	terms, err := parseTerms(input)
	if err != nil {
		return query{}, err
	}
	q := query{terms: terms, bookID: params.Get("bookId"), page: 1, size: 20, kind: "all", scope: "all", source: "all", mode: "exact"}
	if params.Has("bookId") && !core.ValidID(q.bookID) {
		return query{}, invalid("请指定有效文集")
	}
	for name, target := range map[string]*int{"page": &q.page, "pageSize": &q.size} {
		if !params.Has(name) {
			continue
		}
		n, err := strconv.ParseUint(params.Get(name), 10, 31)
		if err != nil || n == 0 || name == "pageSize" && n > 50 {
			return query{}, invalid("请使用有效页码，每页 1 至 50 条")
		}
		*target = int(n)
	}
	for _, field := range []struct {
		name    string
		dest    *string
		choices []string
	}{
		{"kind", &q.kind, []string{"all", "book", "folder", "doc"}},
		{"scope", &q.scope, []string{"all", "title", "body", "path", "quick"}},
		{"source", &q.source, []string{"all", "draft", "published"}},
		{"mode", &q.mode, []string{"exact", "smart", "pinyin", "fuzzy"}},
	} {
		if !params.Has(field.name) {
			continue
		}
		value := params.Get(field.name)
		if !slices.Contains(field.choices, value) {
			return query{}, invalid("请使用有效的搜索范围和筛选条件")
		}
		*field.dest = value
	}
	for i := range q.terms {
		q.terms[i].configure(q.mode)
	}
	return q, nil
}
