package library

import (
	"crypto/rand"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"yechuan/internal/core"
	"yechuan/internal/team"
)

func registerReplacements(api *gin.RouterGroup, protected func(core.Handler) gin.HandlerFunc) {
	// 单机部署使用进程级临时密钥。重启后必须重新取得预览，不落库保存替换内容。
	var key previewKey
	rand.Read(key[:])
	group := api.Group("/search/replace")
	group.POST("/preview", protected(func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
		var in previewRequest
		if err := core.Decode(c.Request, &in); err != nil {
			return nil, err
		}
		return key.preview(c.Request.Context(), tx, u.ID, in)
	}))
	group.POST("/apply", protected(func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
		var in applyRequest
		if err := core.Decode(c.Request, &in); err != nil {
			return nil, err
		}
		out, err := key.apply(c.Request.Context(), tx, u.ID, in)
		if err == nil {
			err = team.CheckQuota(c.Request.Context(), tx, u.ID)
		}
		return out, err
	}))
}
