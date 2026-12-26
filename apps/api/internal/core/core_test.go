package core

import (
	"mime"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestJSONBoundary(t *testing.T) {
	mux := gin.New()
	mux.POST("/api/test/:book", Public(func(c *gin.Context) (any, error) {
		r := c.Request
		var in struct {
			Name string `json:"name"`
		}
		if err := Decode(r, &in); err != nil {
			return nil, err
		}
		if in.Name != "页川" {
			t.Fatal("未正确读取请求字段")
		}
		return struct{}{}, nil
	}))
	for _, tc := range []struct {
		body, contentType, origin string
		want                      int
	}{
		{`{"name":"页川"}`, "application/json", "http://example.com", 200},
		{`{"name":"页川"}`, "application/json", "http://different.test", 403},
		{`{"name":"页川"}`, "text/plain", "", 415},
		{`null`, "application/json", "", 400},
		{`{"role":"owner"}`, "application/json", "", 400},
		{`{"name":"页川"}{}`, "application/json", "", 400},
	} {
		req := httptest.NewRequest(http.MethodPost, "http://example.com/api/test/"+ID(), strings.NewReader(tc.body))
		req.Header.Set("Content-Type", tc.contentType)
		req.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != tc.want || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("请求 %s: %d %s", tc.body, w.Code, w.Body)
		}
	}
}

func TestMultipartBoundary(t *testing.T) {
	mux := gin.New()
	h := func(*gin.Context) (any, error) { return nil, nil }
	mux.POST("/upload", Multipart(h, 100))
	mux.POST("/json", Public(h))
	for _, tc := range []struct {
		route, media, origin string
		status               int
	}{
		{"/upload", "multipart/form-data; boundary=abc", "http://example.com", 200},
		{"/upload", "multipart/form-data; boundary=abc", "http://elsewhere.test", 403},
		{"/upload", "application/json", "http://example.com", 415},
		{"/json", "multipart/form-data; boundary=abc", "http://example.com", 415},
	} {
		r := httptest.NewRequest("POST", tc.route, nil)
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Content-Type", tc.media)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Errorf("表单边界不符 %s %d", tc.route, w.Code)
		}
	}
}

func TestFileResponse(t *testing.T) {
	for _, tc := range []struct{ media, expected, disposition string }{
		{"image/png", "image/png", "inline"},
		{"application/zip", "application/zip", "attachment"},
		{"text/html", "application/octet-stream", "attachment"},
		{"image/svg+xml", "application/octet-stream", "attachment"},
	} {
		mux := gin.New()
		GET(mux, "/api/test/:asset", Public(func(*gin.Context) (any, error) {
			return File{Name: "方案 A.txt", MediaType: tc.media, Data: []byte("abc")}, nil
		}))
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/test/"+ID(), nil))
		h := w.Header()
		disp, params, err := mime.ParseMediaType(h.Get("Content-Disposition"))
		if w.Code != 200 || w.Body.String() != "abc" || err != nil || disp != tc.disposition || params["filename"] != "方案 A.txt" || h.Get("Content-Type") != tc.expected || h.Get("Cache-Control") != "no-store" || h.Get("Cross-Origin-Resource-Policy") != "same-origin" || h.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") {
			t.Errorf("文件响应有误 %v %v", h, err)
		}
	}
}
