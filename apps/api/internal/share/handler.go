package share

import (
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"yechuan/internal/core"
	"yechuan/internal/team"
)

func Register(api *gin.RouterGroup, db *gorm.DB) {
	protected := core.Protected(db, team.CurrentUser)
	links := api.Group("/books/:book/shares")
	core.GET(links, "", protected(func(c *gin.Context, tx *gorm.DB, user core.User) (any, error) {
		q, err := parsePage(c.Request.URL.RawQuery)
		if err != nil {
			return nil, err
		}
		return management{tx, user.ID, c.Param("book")}.list(c.Request.Context(), q)
	}))
	links.POST("", protected(func(c *gin.Context, tx *gorm.DB, user core.User) (any, error) {
		var in createRequest
		if err := core.Decode(c.Request, &in); err != nil {
			return nil, err
		}
		return management{tx, user.ID, c.Param("book")}.create(c.Request.Context(), in)
	}))
	links.POST("/:id/revoke", protected(func(c *gin.Context, tx *gorm.DB, user core.User) (any, error) {
		if err := core.Decode(c.Request, &struct{}{}); err != nil {
			return nil, err
		}
		return management{tx, user.ID, c.Param("book")}.revoke(c.Request.Context(), c.Param("id"))
	}))
	core.GET(links, "/:id/visits", protected(func(c *gin.Context, tx *gorm.DB, user core.User) (any, error) {
		q, err := parsePage(c.Request.URL.RawQuery)
		if err != nil {
			return nil, err
		}
		return management{tx, user.ID, c.Param("book")}.visits(c.Request.Context(), c.Param("id"), q)
	}))
}

type pageQuery struct{ page, size int }

func parsePage(raw string) (pageQuery, error) {
	q := pageQuery{1, 10}
	invalid := core.Error(400, "invalid_page", "请使用有效页码，每页 1 到 100 条")
	params, err := url.ParseQuery(raw)
	if err != nil {
		return q, invalid
	}
	for key, list := range params {
		if len(list) != 1 {
			return q, invalid
		}
		n, err := strconv.ParseUint(list[0], 10, 31)
		if err != nil || n == 0 {
			return q, invalid
		}
		switch key {
		case "page":
			q.page = int(n)
		case "pageSize":
			if n > 100 {
				return q, invalid
			}
			q.size = int(n)
		default:
			return q, invalid
		}
	}
	return q, nil
}
