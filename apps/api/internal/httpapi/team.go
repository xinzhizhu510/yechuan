package httpapi

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"yechuan/internal/aiadmin"
	"yechuan/internal/aiprovider"
	"yechuan/internal/assist"
	"yechuan/internal/comments"
	"yechuan/internal/connector"
	"yechuan/internal/core"
	"yechuan/internal/demo"
	"yechuan/internal/library"
	"yechuan/internal/search"
	"yechuan/internal/share"
	"yechuan/internal/storage"
	"yechuan/internal/team"
	"yechuan/internal/transfer"
)

type importedExample struct {
	ID string `json:"id"`
}

func Team(db *gorm.DB, files *storage.Manager) func(*gin.RouterGroup, *gin.RouterGroup) {
	return TeamWithAI(db, files, aiprovider.New())
}

// TeamWithAI 让集成测试能注入独立的模型客户端，生产地址限制由真实客户端统一执行。
func TeamWithAI(db *gorm.DB, files *storage.Manager, client aiprovider.Client) func(*gin.RouterGroup, *gin.RouterGroup) {
	return func(api, root *gin.RouterGroup) {
		api.Use(func(c *gin.Context) {
			ids := c.Request.Header.Values("X-Space-Id")
			id := c.GetHeader("X-Space-Id")
			if len(ids) > 1 || (id != "" && !core.ValidID(id)) {
				core.WriteError(c, core.Error(400, "invalid_space", "请选择有效空间"))
				return
			}
			ctx := core.WithSpace(c.Request.Context(), id)
			c.Request = c.Request.WithContext(storage.WithManager(ctx, files))
			c.Next()
		})
		team.Register(api, db)
		team.RegisterStorage(api, db, files)
		library.Register(api, db)
		aiadmin.Register(api, db, client)
		connector.Register(api, root, db, files)
		assist.Register(api, db, client)
		comments.Register(api, db)
		search.Register(api, db)
		share.Register(api, db)
		share.RegisterGuest(api, db)
		transfer.Register(api, db)
		protected := core.Protected(db, team.CurrentUser)
		api.POST("/books/example", protected(func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
			ctx := c.Request.Context()
			if err := core.Decode(c.Request, &struct{}{}); err != nil {
				return nil, err
			}
			docs, err := demo.List(ctx, tx)
			if err != nil {
				return nil, err
			}
			if len(docs) == 0 {
				return nil, core.Error(404, "no_examples", "当前没有可导入的示例")
			}
			id, err := team.CreateExample(ctx, tx, u)
			if err != nil {
				return nil, err
			}
			if err := library.Seed(ctx, tx, u, id, docs); err != nil {
				return nil, err
			}
			return importedExample{ID: id}, team.CheckQuota(ctx, tx, u.ID)
		}))
	}
}
