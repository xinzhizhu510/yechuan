package library

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"yechuan/internal/core"
	"yechuan/internal/team"
)

type endpoint func(*gin.Context, service) (any, error)

func Register(api *gin.RouterGroup, db *gorm.DB) {
	protected := core.Protected(db, team.CurrentUser)
	registerReplacements(api, protected)
	inBook := func(handle endpoint) gin.HandlerFunc {
		return protected(func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
			s, err := newService(c.Request.Context(), tx, u.ID, c.Param("book"), c.Request.Method == http.MethodPost)
			if err != nil {
				return nil, err
			}
			out, err := handle(c, s)
			if err == nil && c.Request.Method == http.MethodPost {
				err = team.CheckQuota(c.Request.Context(), tx, u.ID)
			}
			return out, err
		})
	}
	book := api.Group("/books/:book")
	core.GET(book, "/nodes", inBook(func(c *gin.Context, s service) (any, error) {
		return s.nodes(c.Request.Context(), "")
	}))
	core.GET(book, "/nodes/:node", inBook(func(c *gin.Context, s service) (any, error) {
		return s.detail(c.Request.Context(), c.Param("node"), requestedVersion(c))
	}))
	core.GET(book, "/nodes/:node/history", inBook(func(c *gin.Context, s service) (any, error) {
		return s.history(c.Request.Context(), c.Param("node"))
	}))
	book.POST("/nodes", inBook(func(c *gin.Context, s service) (any, error) {
		var in newNode
		if err := core.Decode(c.Request, &in); err != nil {
			return nil, err
		}
		return s.create(c.Request.Context(), in)
	}))
	book.POST("/nodes/:node", inBook(func(c *gin.Context, s service) (any, error) {
		var in mutation
		if err := core.Decode(c.Request, &in); err != nil {
			return nil, err
		}
		return s.change(c.Request.Context(), c.Param("node"), in)
	}))
	book.POST("/nodes/:node/assets", inBook(func(c *gin.Context, s service) (any, error) {
		var in uploadRequest
		if err := core.Decode(c.Request, &in); err != nil {
			return nil, err
		}
		return s.upload(c.Request.Context(), c.Param("node"), in)
	}))
	core.GET(book, "/assets/:asset", inBook(func(c *gin.Context, s service) (any, error) {
		return s.download(c.Request.Context(), c.Param("asset"))
	}))
}

// 显式无效的版本号不能回退到当前版本。先验证文档权限，再处理版本错误。
func requestedVersion(c *gin.Context) *int {
	raw, ok := c.GetQuery("version")
	if !ok {
		return nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		v = 0
	}
	return &v
}
