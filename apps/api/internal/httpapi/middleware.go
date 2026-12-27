package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"yechuan/internal/core"
)

func requestLog(c *gin.Context) {
	start := time.Now()
	var id [12]byte
	rand.Read(id[:])
	rid := hex.EncodeToString(id[:])
	c.Header("X-Request-Id", rid)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "default-src 'self'; img-src 'self' blob:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; style-src 'self' 'unsafe-inline'")
	c.Header("Referrer-Policy", "no-referrer")
	api := c.Request.URL.Path == "/mcp" || strings.HasPrefix(c.Request.URL.Path, "/api/") || c.Request.URL.Path == "/api"
	if api {
		c.Header("Cache-Control", "no-store")
	} else {
		c.Header("Cache-Control", "no-cache")
	}
	c.Next()
	status := c.Writer.Status()
	if api || status >= 400 {
		// 未匹配的 URL 可能包含敏感词、凭据或私密链接，日志只接收路由模板。
		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		slog.Info("HTTP 请求", "requestId", rid, "route", route, "method", c.Request.Method, "status", status, "elapsed", time.Since(start))
	}
}

// 禁用 Gin 默认请求转储，避免异常值、Cookie 和查询条件进入日志。
func recoverRequest(c *gin.Context, _ any) {
	slog.Error("请求异常", "requestId", c.Writer.Header().Get("X-Request-Id"), "stack", string(debug.Stack()))
	if c.Writer.Written() {
		// 输出文件后不能再拼接一份错误 JSON。
		c.Abort()
		panic(http.ErrAbortHandler)
	}
	c.Writer.Header().Del("Set-Cookie")
	core.WriteError(c, core.Error(500, "internal_error", "操作未完成，请稍后重试"))
}
