package connector

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"yechuan/internal/core"
	"yechuan/internal/storage"
	"yechuan/internal/team"
)

func Register(api, root *gin.RouterGroup, db *gorm.DB, files *storage.Manager) {
	RegisterGrants(api, db)
	protected := core.Protected(db, team.CurrentUser)
	core.GET(api, "/connectors/:level/events", protected(eventsHandler))
	core.GET(api, "/connectors/review/:id", protected(func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
		return review(c.Request.Context(), tx, u, c.Param("id"), "", "")
	}))
	core.GET(api, "/connectors/review/:id/images/:asset", protected(func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
		return review(c.Request.Context(), tx, u, c.Param("id"), "", c.Param("asset"))
	}))
	api.POST("/connectors/review/:id", protected(func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
		var in struct {
			Decision string `json:"decision"`
		}
		if err := core.Decode(c.Request, &in); err != nil {
			return nil, err
		}
		if in.Decision != "accept" && in.Decision != "reject" {
			return nil, grantInvalid("请选择接受或拒绝")
		}
		return review(c.Request.Context(), tx, u, c.Param("id"), in.Decision, "")
	}))
	api.POST("/open/v1/:tool", core.Public(openHandler(db)))
	root.POST("/mcp", core.Public(mcpHandler(db, files)))
}
func eventsHandler(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
	ctx := c.Request.Context()
	f := filterEvents{level: c.Param("level"), uid: c.Request.URL.Query().Get("userId"), space: c.Request.URL.Query().Get("spaceId"), grant: c.Request.URL.Query().Get("connectionId"), tool: c.Request.URL.Query().Get("tool"), state: c.Request.URL.Query().Get("state"), pending: c.Request.URL.Query().Get("pending") == "true"}
	f.keyword = c.Request.URL.Query().Get("keyword")
	switch f.level {
	case "mine":
		f.uid = u.ID
	case "platform", "team":
		if err := RequireManager(ctx, tx, u, f.level); err != nil {
			return nil, err
		}
		if f.level == "team" {
			f.space = core.SpaceID(ctx, u.ID)
		}
	default:
		return nil, grantDenied()
	}
	f.page, _ = strconv.Atoi(c.DefaultQuery("page", "1"))
	f.size, _ = strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	if f.page < 1 || f.page > 1000000 || f.size < 1 || f.size > 100 {
		return nil, grantInvalid("请检查页码和每页条数")
	}
	for key, p := range map[string]*time.Time{"from": &f.from, "to": &f.to} {
		if value := c.Request.URL.Query().Get(key); value != "" {
			d, err := time.Parse(time.RFC3339, value)
			if err != nil {
				return nil, grantInvalid("请选择有效时间范围")
			}
			*p = d.UTC()
		}
	}
	return listEvents(ctx, tx, f)
}
