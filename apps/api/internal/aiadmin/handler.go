package aiadmin

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"yechuan/internal/aiprovider"
	"yechuan/internal/core"
	"yechuan/internal/team"
)

func Register(api *gin.RouterGroup, db *gorm.DB, client aiprovider.Client) {
	protected := core.Protected(db, team.CurrentUser)
	setting := func(path string, h core.Handler) {
		core.GET(api, path, protected(h))
		api.POST(path, protected(h))
	}
	setting("/admin/ai/policy", func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
		in, err := edit[policyInput](c)
		if err != nil {
			return nil, err
		}
		return platformSettings(c.Request.Context(), tx, u, in)
	})
	setting("/ai/settings", func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
		in, err := edit[settingsInput](c)
		if err != nil {
			return nil, err
		}
		return spaceSettings(c.Request.Context(), tx, u.ID, in)
	})
	setting("/ai/members/:uid", restrictionHandler("member", "uid"))
	setting("/books/:book/ai-policy", restrictionHandler("book", "book"))
	api.POST("/ai/settings/test", core.Public(testHandler(db, client)))
	core.GET(api, "/ai/usage", protected(usageHandler))
}

func edit[T any](c *gin.Context) (*T, error) {
	if c.Request.Method != http.MethodPost {
		return nil, nil
	}
	in := new(T)
	return in, core.Decode(c.Request, in)
}

func restrictionHandler(kind, param string) core.Handler {
	return func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
		in, err := edit[restrictionInput](c)
		if err != nil {
			return nil, err
		}
		return manageRestriction(c.Request.Context(), tx, u.ID, kind, c.Param(param), in)
	}
}

func testHandler(db *gorm.DB, client aiprovider.Client) core.PublicHandler {
	return func(c *gin.Context) (any, error) {
		ctx := c.Request.Context()
		var lease Lease
		_, err := core.RunProtected(c, db, team.CurrentUser, func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
			var in testInput
			if err := core.Decode(c.Request, &in); err != nil {
				return nil, err
			}
			var err error
			lease, err = reserveTest(ctx, tx, u.ID, in.Version, c.Writer.Header().Get("X-Request-Id"))
			return nil, err
		})
		if err != nil {
			return nil, err
		}
		// 先提交操作号并释放数据库锁，再发固定测试文本；失败也计次，重试不重复发出请求。
		probe, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		used, err := aiprovider.Test(probe, client, lease.Config)
		status := "success"
		if err != nil {
			status, _ = core.PublicProblem(err)
		}
		elapsed := time.Since(lease.start).Milliseconds()
		if settleErr := Finish(ctx, db, lease, used, status); settleErr != nil {
			return nil, settleErr
		}
		if err != nil {
			return nil, err
		}
		return testView{Success: true, Model: lease.Config.Model, Host: host(lease.Config.Endpoint), DurationMS: elapsed}, nil
	}
}

func usageHandler(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
	params := c.Request.URL.Query()
	page, errPage := strconv.Atoi(params.Get("page"))
	size, errSize := strconv.Atoi(params.Get("pageSize"))
	if !params.Has("page") {
		page, errPage = 1, nil
	}
	if !params.Has("pageSize") {
		size, errSize = 20, nil
	}
	if errPage != nil || errSize != nil || page < 1 || page > 1_000_000 || size < 1 || size > 100 {
		return nil, core.Error(400, "invalid_page", "请检查页码和每页数量")
	}
	scope := params.Get("scope")
	if scope == "" {
		scope = "mine"
	}
	return usage(c.Request.Context(), tx, u, scope, page, size)
}
