package team

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"yechuan/internal/core"
	"yechuan/internal/storage"
)

// 仅系统管理员可查看、测试或修改。文集所有者和文集管理员不自动拥有系统权限。
func RegisterStorage(api *gin.RouterGroup, db *gorm.DB, files *storage.Manager) {
	registerMigrations(api, db, files)
	protected := core.Protected(db, CurrentUser)
	core.GET(api, "/admin/storage", protected(func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
		if !u.Admin {
			return nil, forbidden()
		}
		s, err := files.Settings(c.Request.Context(), tx)
		if err != nil {
			return nil, err
		}
		return describeStorage(s), nil
	}))
	for _, suffix := range []string{"", "/test"} {
		api.POST("/admin/storage"+suffix, protected(func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
			if !u.Admin {
				return nil, forbidden()
			}
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
			var input storageRequest
			if err := core.Decode(c.Request, &input); err != nil {
				return nil, err
			}
			return changeStorage(c.Request.Context(), tx, files, u, input, suffix != "")
		}))
	}
}
