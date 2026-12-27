package httpapi

import (
	"context"
	"io/fs"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"yechuan/internal/core"
	"yechuan/internal/demo"
)

type health struct {
	Status string `json:"status"`
}

type DemoReader interface {
	Ready(context.Context) error
	List(context.Context) ([]demo.Document, error)
}

func unavailable(c *gin.Context) {
	core.WriteError(c, core.Error(503, "database_unavailable", "文档服务暂时不可用，请稍后重试"))
}

// New 按 /api 路由组注册业务。静态文件仅开放构建入口和打包资源。
func New(web fs.FS, store DemoReader, features ...func(*gin.RouterGroup, *gin.RouterGroup)) *gin.Engine {
	engine := gin.New()
	engine.RedirectTrailingSlash = false
	engine.HandleMethodNotAllowed = true
	_ = engine.SetTrustedProxies(nil)
	engine.Use(requestLog, gin.CustomRecoveryWithWriter(nil, recoverRequest))
	engine.NoRoute(func(c *gin.Context) { core.WriteError(c, core.Error(404, "not_found", "接口不存在")) })
	engine.NoMethod(func(c *gin.Context) {
		core.WriteError(c, core.Error(405, "method_not_allowed", "当前接口不支持该请求方式"))
	})
	api := engine.Group("/api")
	for _, register := range features {
		register(api, engine.Group(""))
	}
	core.GET(engine, "/healthz", func(c *gin.Context) { c.JSON(http.StatusOK, health{"ok"}) })
	core.GET(engine, "/readyz", func(c *gin.Context) {
		if info, err := fs.Stat(web, "index.html"); err != nil || !info.Mode().IsRegular() {
			core.WriteError(c, core.Error(503, "missing_web_build", "页面尚未构建"))
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := store.Ready(ctx); err != nil {
			unavailable(c)
			return
		}
		c.JSON(http.StatusOK, health{"ready"})
	})
	core.GET(api, "/demo", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
		defer cancel()
		docs, err := store.List(ctx)
		if err != nil {
			unavailable(c)
			return
		}
		c.JSON(http.StatusOK, docs)
	})
	assets := http.FileServerFS(web)
	core.GET(engine, "/assets/:file", func(c *gin.Context) {
		if info, err := fs.Stat(web, "assets/"+c.Param("file")); err != nil || !info.Mode().IsRegular() {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
		assets.ServeHTTP(c.Writer, c.Request)
	})
	core.GET(engine, "/yechuan.svg", gin.WrapH(assets))
	core.GET(engine, "/", func(c *gin.Context) {
		if info, err := fs.Stat(web, "index.html"); err != nil || !info.Mode().IsRegular() {
			c.String(http.StatusServiceUnavailable, "页面尚未构建")
			return
		}
		assets.ServeHTTP(c.Writer, c.Request)
	})
	return engine
}
