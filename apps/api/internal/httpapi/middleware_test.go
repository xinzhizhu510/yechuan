package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"

	"yechuan/internal/core"
)

func TestAPIBoundary(t *testing.T) {
	var logs bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(before) })
	h := New(fstest.MapFS{}, fakeStore{}, func(m, _ *gin.RouterGroup) {
		m.POST("/login", core.Public(func(*gin.Context) (any, error) {
			return nil, errors.New("sensitive-content")
		}))
		m.GET("/test/:node", func(c *gin.Context) {
			c.Header("Set-Cookie", "sensitive-cookie")
			panic("sensitive-panic")
		})
	})
	for _, tc := range []struct {
		method, path, code, allow string
		want                      int
	}{
		{"POST", "/api/demo", "method_not_allowed", "GET, HEAD", 405},
		{"GET", "/api/login", "method_not_allowed", "POST", 405},
		{"DELETE", "/api/not-registered", "not_found", "", 404},
		{"GET", "/api/test/private-node", "internal_error", "", 500},
		{"POST", "/api/login", "internal_error", "", 500},
	} {
		logs.Reset()
		req := httptest.NewRequest(tc.method, tc.path+"?name=sensitive-query", strings.NewReader("sensitive-content"))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		var res struct{ Code, Message, RequestID string }
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || res.Code != tc.code || res.RequestID == "" || res.RequestID != w.Header().Get("X-Request-Id") || res.Message == "" || w.Code != tc.want || w.Header().Get("Allow") != tc.allow || w.Header().Get("Set-Cookie") != "" {
			t.Errorf("接口 %s %s %d %s", tc.method, tc.path, w.Code, w.Body.String())
		}
		if strings.Contains(logs.String()+w.Body.String(), "sensitive-") || strings.Contains(logs.String(), "private-node") {
			t.Fatal("日志泄露原始请求或异常")
		}
		for _, field := range []string{res.RequestID, "route", "method", "status", "elapsed"} {
			if !strings.Contains(logs.String(), field) {
				t.Fatalf("缺少日志字段 %s", field)
			}
		}
	}
}
