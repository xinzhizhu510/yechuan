package connector

import (
	"encoding/json"
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"slices"
	"testing"
	"yechuan/internal/core"
)

func TestCatalogSeparation(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range catalog {
		if seen[s.name] || s.name == "check_target" {
			t.Fatalf("工具 %s 重复或越界", s.name)
		}
		seen[s.name] = true
		output := s.definition().(map[string]any)
		if _, err := json.Marshal(output); err != nil {
			t.Fatal(err)
		}
		required := output["inputSchema"].(map[string]any)["required"].([]string)
		if s.write && !slices.Contains(required, "operationId") {
			t.Fatal(s.name)
		}
		if _, err := s.parse(json.RawMessage(`{"commit":true,"confirmed":true}`)); err == nil {
			t.Fatal(s.name)
		}
	}
	if !seen["prepare_publish"] || !seen["prepare_update"] || seen["publish"] {
		t.Fatal("不能跳过确认")
	}
}
func TestExternalAuth(t *testing.T) {
	token, _ := newGrantToken()
	for _, tc := range []struct {
		origin string
		bearer int
		valid  bool
	}{
		{"", 0, false}, {"https://other.example", 1, false}, {"null", 1, false}, {"", 2, false}, {"", 1, true}, {"https://yc.example", 1, true},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("POST", "https://yc.example/mcp?token="+token, nil)
		c.Request.Header.Set("Cookie", "session="+token)
		c.Request.Header.Set("Origin", tc.origin)
		for range tc.bearer {
			c.Request.Header.Add("Authorization", "Bearer "+token)
		}
		i, err := externalCall(c, false)
		if (err == nil) != tc.valid || tc.valid && (i.base != "https://yc.example" || i.token != token) {
			t.Fatalf("意外鉴权结果 %+v", tc)
		}
	}
}
func TestTargetNoSilentFallback(t *testing.T) {
	a, b := Target{SpaceID: core.ID(), BookID: core.ID()}, Target{SpaceID: core.ID(), BookID: core.ID()}
	c := Connection{Destination: a, TemplateID: "issue", Rules: []Rule{{Target: b, Project: "bimai", TemplateID: "manual"}}}
	if target, tid := pickTarget(c, Request{Project: "BIMAI"}); target != b || tid != "manual" {
		t.Fatal("映射错误")
	}
	if target, _ := pickTarget(c, Request{BookID: a.BookID, Project: "bimai"}); target.SpaceID != "" {
		t.Fatal("显式指定部分路径不得隐式补齐")
	}
	if target, _ := pickTarget(c, Request{}); target != a {
		t.Fatal("默认位置错误")
	}
}
