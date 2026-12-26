package comments

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"yechuan/internal/core"
	"yechuan/internal/team"
)

type listFilter struct {
	page, size, documentVersion int
	scope, state                string
}

func (q listFilter) offset() int { return (q.page - 1) * q.size }

func parseFilter(raw string, replies bool) (listFilter, error) {
	q := listFilter{page: 1, size: 20}
	bad := core.Error(400, "invalid_page", "请检查讨论筛选条件，页码从 1 开始，每页 1 至 100 条")
	params, err := url.ParseQuery(raw)
	if err != nil {
		return q, bad
	}
	for key, values := range params {
		if len(values) != 1 || replies && (key != "page" && key != "pageSize") {
			return q, bad
		}
		v := values[0]
		switch key {
		case "scope":
			if v != internal && v != published {
				return q, bad
			}
			q.scope = v
		case "state":
			if v != open && v != resolved {
				return q, bad
			}
			q.state = v
		case "page", "pageSize", "documentVersion":
			n, err := strconv.ParseUint(v, 10, 32)
			if err != nil || n == 0 {
				return q, bad
			}
			switch key {
			case "page":
				q.page = int(n)
			case "pageSize":
				if n > 100 {
					return q, bad
				}
				q.size = int(n)
			case "documentVersion":
				q.documentVersion = int(n)
			}
		default:
			return q, bad
		}
	}
	return q, nil
}

type endpoint func(*gin.Context, service) (any, error)

func Register(api *gin.RouterGroup, db *gorm.DB) {
	protected := core.Protected(db, team.CurrentUser)
	inDocument := func(fn endpoint) gin.HandlerFunc {
		return protected(func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
			if id := c.Param("comment"); id != "" && !core.ValidID(id) {
				return nil, missingThread()
			}
			write := c.Request.Method == http.MethodPost
			if write {
				if c.Request.URL.RawQuery != "" {
					return nil, invalid("请在请求正文中提交评论参数")
				}
				c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
			}
			s, err := newService(c.Request.Context(), tx, u, c.Param("book"), c.Param("node"), write)
			if err != nil {
				return nil, err
			}
			return fn(c, s)
		})
	}
	group := api.Group("/books/:book/nodes/:node/comments")
	core.GET(group, "", inDocument(func(c *gin.Context, s service) (any, error) {
		q, err := parseFilter(c.Request.URL.RawQuery, false)
		if err != nil {
			return nil, err
		}
		return s.list(c.Request.Context(), q)
	}))
	group.POST("", inDocument(func(c *gin.Context, s service) (any, error) {
		var in createRequest
		if err := core.Decode(c.Request, &in); err != nil {
			return nil, err
		}
		return s.create(c.Request.Context(), in)
	}))
	core.GET(group, "/:comment", inDocument(func(c *gin.Context, s service) (any, error) {
		if c.Request.URL.RawQuery != "" {
			return nil, core.Error(400, "invalid_page", "讨论详情不接受筛选参数")
		}
		return s.detail(c.Request.Context(), c.Param("comment"))
	}))
	core.GET(group, "/:comment/replies", inDocument(func(c *gin.Context, s service) (any, error) {
		q, err := parseFilter(c.Request.URL.RawQuery, true)
		if err != nil {
			return nil, err
		}
		return s.replies(c.Request.Context(), c.Param("comment"), q)
	}))
	group.POST("/:comment/replies", inDocument(func(c *gin.Context, s service) (any, error) {
		var in replyRequest
		if err := core.Decode(c.Request, &in); err != nil {
			return nil, err
		}
		return s.change(c.Request.Context(), c.Param("comment"), addReply, in.Version, in.Content)
	}))
	for _, action := range []string{resolve, reopen} {
		group.POST("/:comment/"+action, inDocument(func(c *gin.Context, s service) (any, error) {
			var in stateRequest
			if err := core.Decode(c.Request, &in); err != nil {
				return nil, err
			}
			result, err := s.change(c.Request.Context(), c.Param("comment"), action, in.Version, "")
			return result.Thread, err
		}))
	}
}
