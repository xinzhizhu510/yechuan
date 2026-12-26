package team

import (
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"yechuan/internal/core"
	"yechuan/internal/storage"
)

func migrationPagination(raw string) (listQuery, error) {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return listQuery{}, invalidPage()
	}
	for key := range values {
		if key != "page" && key != "pageSize" {
			return listQuery{}, invalidPage()
		}
	}
	if len(values) == 0 {
		return listQuery{Page: 1, Size: 20}, nil
	}
	return parseListQuery(raw)
}

func registerMigrations(api *gin.RouterGroup, db *gorm.DB, m *storage.Manager) {
	protected := core.Protected(db, CurrentUser)
	admin := func(h core.Handler) gin.HandlerFunc {
		return protected(func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
			if !u.Admin {
				return nil, forbidden()
			}
			if id := c.Param("migration"); id != "" && !core.ValidID(id) {
				return nil, migrationProblem(storage.ErrMigrationMissing)
			}
			if c.Request.Method == http.MethodPost {
				if c.Request.URL.RawQuery != "" {
					return nil, invalidStorage("请通过请求正文提交迁移参数")
				}
				c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
			}
			return h(c, tx, u)
		})
	}
	group := api.Group("/admin/storage/migrations")
	core.GET(group, "/preview", admin(func(c *gin.Context, tx *gorm.DB, _ core.User) (any, error) {
		q, err := url.ParseQuery(c.Request.URL.RawQuery)
		if err != nil || len(q) != 2 || len(q["source"]) != 1 || len(q["target"]) != 1 {
			return nil, migrationProblem(storage.ErrMigrationDirection)
		}
		source, target := q.Get("source"), q.Get("target")
		plan, err := m.PreviewMigration(c.Request.Context(), tx, source, target)
		if err != nil {
			return nil, migrationProblem(err)
		}
		return migrationPreview{migrationCounts: countsOf(plan.MigrationTotals), Source: source, Target: target, Configured: plan.Configured, Version: plan.Version, ActiveID: plan.ActiveID}, nil
	}))
	core.GET(group, "", admin(func(c *gin.Context, tx *gorm.DB, _ core.User) (any, error) {
		q, err := migrationPagination(c.Request.URL.RawQuery)
		if err != nil {
			return nil, err
		}
		return migrationPage(c.Request.Context(), tx, q)
	}))
	core.GET(group, "/:migration", admin(func(c *gin.Context, tx *gorm.DB, _ core.User) (any, error) {
		job, err := storage.MigrationByID(c.Request.Context(), tx, c.Param("migration"))
		if err != nil {
			return nil, migrationProblem(err)
		}
		return describeMigration(job), nil
	}))
	core.GET(group, "/:migration/failures", admin(func(c *gin.Context, tx *gorm.DB, _ core.User) (any, error) {
		q, err := migrationPagination(c.Request.URL.RawQuery)
		if err != nil {
			return nil, err
		}
		return failurePage(c.Request.Context(), tx, c.Param("migration"), q)
	}))
	group.POST("", admin(func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
		var input startMigrationRequest
		if err := core.Decode(c.Request, &input); err != nil {
			return nil, err
		}
		return enqueueMigration(c.Request.Context(), tx, m, u, input, "")
	}))
	group.POST("/:migration/retry", admin(func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
		var input retryMigrationRequest
		if err := core.Decode(c.Request, &input); err != nil {
			return nil, err
		}
		return enqueueMigration(c.Request.Context(), tx, m, u, startMigrationRequest{Version: input.Version}, c.Param("migration"))
	}))
	group.POST("/:migration/cancel", admin(func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
		var input *struct{}
		if err := core.Decode(c.Request, &input); err != nil {
			return nil, err
		}
		if input == nil {
			return nil, invalidStorage("请提交空对象")
		}
		return cancelMigration(c.Request.Context(), tx, u, c.Param("migration"))
	}))
}
