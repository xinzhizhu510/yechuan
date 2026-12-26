package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"yechuan/internal/demo"
	"yechuan/internal/storage"
)

type fakeStore struct {
	docs []demo.Document
	err  error
}

func (s fakeStore) Ready(context.Context) error                   { return s.err }
func (s fakeStore) List(context.Context) ([]demo.Document, error) { return s.docs, s.err }

func TestWorkspace(t *testing.T) {
	fs := fstest.MapFS{"index.html": {Data: []byte("页川")}, "secret": {Data: []byte("hidden")}, "assets/app.js": {Data: []byte("ok")}}
	h := New(fs, fakeStore{docs: []demo.Document{{ID: "test-id", Title: "示例", Section: "章节", Body: "正文"}}})
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/", 200}, {"GET", "/assets/app.js", 200}, {"GET", "/secret", 404}, {"GET", "/healthz", 200}, {"GET", "/readyz", 200}, {"GET", "/api/demo", 200}, {"POST", "/api/demo", 405}, {"GET", "/api/missing", 404},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			t.Parallel()
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			if w.Code != tc.status || w.Header().Get("X-Request-Id") == "" {
				t.Fatalf("status=%d, response=%s", w.Code, w.Body)
			}
			if tc.path == "/api/demo" && tc.method == http.MethodGet {
				var docs []demo.Document
				if err := json.Unmarshal(w.Body.Bytes(), &docs); err != nil || len(docs) == 0 {
					t.Fatalf("示例响应异常 %v", err)
				}
				seen := map[string]bool{}
				for _, d := range docs {
					if seen[d.ID] || d.ID == "" || d.Title == "" || d.Body == "" || d.Section == "" {
						t.Fatalf("示例数据异常 %q", d.ID)
					}
					seen[d.ID] = true
				}
			}
		})
	}
}

func TestMissingWebBuild(t *testing.T) {
	h := New(fstest.MapFS{}, fakeStore{})
	for path, status := range map[string]int{"/healthz": 200, "/readyz": 503, "/": 503} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != status {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
}

func TestDatabaseFailure(t *testing.T) {
	fs := fstest.MapFS{"index.html": {Data: []byte("页川")}}
	h := New(fs, fakeStore{err: errors.New("private credentials"), docs: []demo.Document{{Title: "私有标题"}}})
	for path, status := range map[string]int{"/healthz": 200, "/readyz": 503, "/api/demo": 503} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != status || strings.Contains(w.Body.String(), "private") || strings.Contains(w.Body.String(), "私有标题") {
			t.Errorf("%s: %d %s", path, w.Code, w.Body)
		}
		if status == 503 {
			var result map[string]string
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result["code"] != "database_unavailable" || result["requestId"] == "" || result["requestId"] != w.Header().Get("X-Request-Id") {
				t.Errorf("%s: 错误响应格式异常 %s", path, w.Body)
			}
		}
	}
}

func TestEmptyDemo(t *testing.T) {
	h := New(fstest.MapFS{}, fakeStore{docs: []demo.Document{}})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/demo", nil))
	if w.Code != 200 || strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatalf("空示例应返回空数组，实际响应 %d %s", w.Code, w.Body)
	}
}

// 挂载全部业务路由，检查固定路径和参数路径共存时的匹配与入参校验。
// 非法资源 ID 应在打开数据库事务之前返回，不需要伪造会话。
func TestTeamRoutes(t *testing.T) {
	h := New(fstest.MapFS{}, fakeStore{}, Team(nil, &storage.Manager{}))
	const book = "/api/books/0123456789abcdef0123456789abcdef"
	for _, tc := range []struct {
		method, path string
		status       int
		code         string
	}{
		{"GET", "/api/books/bad/members", 404, "not_found"},
		{"GET", book + "/nodes/bad/history", 404, "not_found"},
		{"GET", book + "/assets/bad", 404, "not_found"},
		{"POST", "/api/users/bad", 404, "not_found"},
		{"POST", book + "/nodes/bad/assets", 404, "not_found"},
		{"GET", "/api/books/example", 405, "method_not_allowed"},
		{"GET", "/api/books/", 404, "not_found"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		var response struct{ Code, RequestID string }
		err := json.Unmarshal(w.Body.Bytes(), &response)
		if err != nil || w.Code != tc.status || response.Code != tc.code || response.RequestID == "" || response.RequestID != w.Header().Get("X-Request-Id") || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s %s 返回 %d %s", tc.method, tc.path, w.Code, w.Body)
		}
	}
}
