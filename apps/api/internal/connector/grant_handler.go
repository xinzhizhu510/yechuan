package connector

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"yechuan/internal/core"
	"yechuan/internal/team"
)

// 连接管理必须使用本人登录会话，外部助手令牌不能修改自身授权。
func RegisterGrants(api *gin.RouterGroup, db *gorm.DB) {
	protected := core.Protected(db, team.CurrentUser)
	core.GET(api, "/connectors", protected(func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
		return grantsForUser(c.Request.Context(), tx, u)
	}))
	api.POST("/connectors", protected(func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
		var in grantInput
		if err := core.Decode(c.Request, &in); err != nil {
			return nil, err
		}
		return changeGrant(c.Request.Context(), tx, u, in)
	}))
	core.GET(api, "/connectors/:level/policy", protected(func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
		return grantAdminOverview(c.Request.Context(), tx, u, c.Param("level"))
	}))
	core.GET(api, "/connectors/:level/grants", protected(func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
		ctx := c.Request.Context()
		scopeID, err := grantManagerScope(ctx, tx, u, c.Param("level"), false, false)
		if err != nil {
			return nil, err
		}
		page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
		size, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
		keyword := strings.TrimSpace(c.Request.URL.Query().Get("keyword"))
		if page < 1 || page > 1000000 || size < 1 || size > 100 || utf8.RuneCountInString(keyword) > 128 {
			return nil, grantInvalid("请检查页码、每页条数和搜索条件")
		}
		return adminGrants(ctx, tx, scopeID, keyword, page, size)
	}))
	api.POST("/connectors/:level/policy", protected(func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
		var in grantAdminInput
		if err := core.Decode(c.Request, &in); err != nil {
			return nil, err
		}
		return nil, changeGrantPolicy(c.Request.Context(), tx, u, c.Param("level"), in)
	}))
}
