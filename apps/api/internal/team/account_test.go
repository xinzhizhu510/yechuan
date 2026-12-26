package team

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"yechuan/internal/core"
)

func TestRegistrationPolicyModes(t *testing.T) {
	for _, s := range []string{"open", "invite", "closed", "admin", "", " open "} {
		if validRegistration(s) != (s == "open" || s == "invite" || s == "closed") {
			t.Fatalf("注册策略校验错误，值为 %q", s)
		}
	}
}

func TestRegistrationBoundaries(t *testing.T) {
	for _, body := range []string{
		`{"name":"写作者","password":"examplecredential","admin":true}`,
		`{"name":"写作者","password":"examplecredential","role":"owner"}`,
		`{"name":"写作者","password":"examplecredential","canCreate":true}`,
	} {
		var req registrationRequest
		r := httptest.NewRequest("POST", "/api/register", strings.NewReader(body))
		if err := core.Decode(r, &req); err == nil {
			t.Fatal("注册请求不得接受管理员或团队权限")
		}
	}
	u := core.User{ID: core.ID(), Nickname: "写作者", Name: "测试"}
	reply := registrationResponse{User: u, recoveryResponse: recoveryResponse{Code: core.ID()}}
	raw, err := json.Marshal(reply)
	if err != nil || !strings.Contains(string(raw), `"recoveryCode":`) {
		t.Fatal("注册成功时应一次性返回恢复码")
	}
	for _, response := range []any{u, sessionResponse{Registration: "open", User: &u}, credential{User: u, Hash: []byte("test"), Salt: []byte("test")}} {
		raw, err = json.Marshal(response)
		if err != nil || strings.Contains(string(raw), "recovery") || strings.Contains(string(raw), "Salt") || strings.Contains(string(raw), "Hash") {
			t.Fatal("账号、列表和会话不得返回秘密凭据")
		}
	}
}

func TestDeviceClassification(t *testing.T) {
	for _, tc := range []struct{ ua, want string }{
		{"Mozilla Windows Chrome/120 Safari/567 Edg/120", "Edge · Windows"},
		{"Mozilla iPhone Safari/12", "Safari · iOS"},
		{"private-device-id", "其他客户端"},
	} {
		r := httptest.NewRequest("POST", "/api/login", nil)
		r.Header.Set("User-Agent", tc.ua)
		if got := deviceContext(r).Value(deviceKey{}); got != tc.want {
			t.Fatalf("未正确归类设备，得到 %q", got)
		}
	}
}

func TestInvalidCredentialBeforeLogin(t *testing.T) {
	for _, bad := range []string{"", "too short", strings.Repeat("字", 25)} {
		if err := verifyPassword(t.Context(), nil, core.ID(), bad); err == nil {
			t.Fatal("敏感操作应拒绝无效密码")
		}
	}
	for _, req := range []recoveryRequest{
		{loginRequest: loginRequest{Name: "作者"}, RecoveryCode: ""},
		{loginRequest: loginRequest{Name: ""}, RecoveryCode: core.ID()},
	} {
		if err := (sessionService{}).recover(t.Context(), req); err == nil {
			t.Fatal("应拒绝无效恢复请求")
		}
	}
}
