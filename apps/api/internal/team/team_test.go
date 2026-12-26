package team

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"

	"yechuan/internal/core"
)

func TestMemberPermissions(t *testing.T) {
	for _, tc := range []struct {
		actor, current, next string
		ok                   bool
	}{
		{"owner", "", "admin", true}, {"owner", "editor", "admin", true}, {"owner", "owner", "reader", false}, {"owner", "editor", "owner", false},
		{"owner", "", "remove", false}, {"admin", "", "reader", true}, {"admin", "reader", "editor", true}, {"admin", "editor", "remove", true},
		{"admin", "", "admin", false}, {"admin", "admin", "remove", false}, {"admin", "admin", "reader", false}, {"admin", "owner", "remove", false},
		{"editor", "", "reader", false}, {"reader", "reader", "editor", false},
	} {
		if err := checkMember(tc.actor, tc.current, tc.next); (err == nil) != tc.ok {
			t.Errorf("%+v: %v", tc, err)
		}
	}
}

func TestBookState(t *testing.T) {
	for _, tc := range []struct {
		role, action      string
		archived, deleted bool
		version           int
		ok                bool
	}{
		{"owner", "update", false, false, 2, true}, {"owner", "update", false, false, 1, false},
		{"owner", "archive", false, false, 2, true}, {"owner", "archive", true, false, 2, false},
		{"owner", "update", true, false, 2, false}, {"owner", "delete", true, false, 2, true},
		{"owner", "restore", true, true, 2, true}, {"owner", "restore", false, false, 2, false},
		{"owner", "transfer", false, true, 2, false}, {"admin", "transfer", false, false, 2, false},
		{"admin", "delete", false, false, 2, false}, {"reader", "preference", true, false, 1, true},
		{"reader", "update", false, false, 2, false}, {"owner", "preference", false, true, 2, false},
	} {
		b := book{Role: tc.role, Archived: tc.archived, Deleted: tc.deleted, Version: 2}
		if err := b.authorizeChange(change{Action: tc.action, Version: tc.version}); (err == nil) != tc.ok {
			t.Errorf("%+v: %v", tc, err)
		}
	}
	if _, err := CreateExample(t.Context(), nil, core.User{}); err == nil {
		t.Fatal("示例导入绕过创建权限")
	}
}

func TestBookContract(t *testing.T) {
	input := `{"action":"update","name":"  研发 🌱 ","visibility":"members","description":"简介","review":true,"version":3}`
	r := httptest.NewRequest("POST", "/", strings.NewReader(input))
	var in change
	if err := core.Decode(r, &in); err != nil {
		t.Fatal(err)
	}
	if err := in.validate(); err != nil || !in.Review || in.Name != "研发 🌱" || in.Version != 3 {
		t.Fatalf("解析失败: %+v %v", in, err)
	}
	for _, bad := range []bookFields{
		{Name: "  ", Visibility: "team"}, {Name: "\n以\r内", Visibility: "private"},
		{Name: "越权", Visibility: "public"}, {Name: strings.Repeat("页", 121), Visibility: "team"},
		{Name: "超长", Description: strings.Repeat("川", 1001), Visibility: "members"},
	} {
		if bad.validate() == nil {
			t.Errorf("应拒绝非法文集 %s", bad.Name)
		}
	}
	var b book
	b.bookFields = in.bookFields
	b.preference = preference{Group: "我的", Pinned: true, Starred: true, Position: 2}
	raw, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"group":"我的"`, `"pinned":true`, `"starred":true`, `"position":2`, `"review":true`, `"name":"研发 🌱"`} {
		if !strings.Contains(string(raw), field) {
			t.Errorf("字段缺失: %s", field)
		}
	}
}

func TestPasswordValidation(t *testing.T) {
	if validPassword("123456789") || validPassword(strings.Repeat("字", 25)) || validPassword(strings.Repeat(" ", 15)) {
		t.Fatal("无效密码被接受")
	}
	if !validPassword("0123456789") || !validPassword(strings.Repeat("字", 24)) {
		t.Fatal("有效密码被拒绝")
	}
}

func TestLoginLimitConcurrent(t *testing.T) {
	a := &auth{}
	var calls sync.WaitGroup
	var allowed atomic.Int32
	for i := 0; i < 32; i++ {
		calls.Go(func() {
			r := httptest.NewRequest("POST", "/api/login", nil)
			r.Header.Set("X-Forwarded-For", core.ID())
			if a.allow(r) {
				allowed.Add(1)
			}
		})
	}
	calls.Wait()
	if allowed.Load() != 20 {
		t.Fatalf("同一来源实际允许 %d 次尝试", allowed.Load())
	}
	r := httptest.NewRequest("POST", "/api/login", nil)
	r.RemoteAddr = "192.0.2.5:3400"
	if !a.allow(r) {
		t.Fatal("误伤其他来源")
	}
}

func TestUnauthenticated(t *testing.T) {
	t.Setenv("YECHUAN_SETUP_CODE", "")
	mux := gin.New()
	Register(mux.Group("/api"), nil)
	for _, tc := range []struct {
		path, body string
		status     int
	}{
		{"/api/login", `{"name":"member","password":"bad"}`, 401},
		{"/api/setup", `{"name":"admin","password":"placeholder","code":""}`, 403},
		{"/api/setup", `{"name":"admin","password":"placeholder","code":"","admin":true}`, 400},
	} {
		r := httptest.NewRequest("POST", tc.path, strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != tc.status || strings.Contains(w.Body.String(), "placeholder") || len(w.Result().Cookies()) != 0 {
			t.Errorf("%s: %d %s", tc.path, w.Code, w.Body.String())
		}
	}
	r := httptest.NewRequest("GET", "/api/books", nil)
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: "fake"})
	if _, err := CurrentUser(t.Context(), nil, r); err == nil {
		t.Fatal("非法会话应被拒绝")
	}
}
