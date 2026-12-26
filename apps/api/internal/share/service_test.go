package share

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestSharePage(t *testing.T) {
	for raw, want := range map[string]pageQuery{
		"": {1, 10}, "page=3": {3, 10}, "pageSize=100&page=2": {2, 100},
	} {
		got, err := parsePage(raw)
		if err != nil || got != want {
			t.Fatalf("分页 %q: %+v %v", raw, got, err)
		}
	}
	for _, raw := range []string{"unknown=2", "page=0", "pageSize=-1", "page=2&page=3", "pageSize=101", "page=2147483648", "pageSize=", "page=%ZZ"} {
		if _, err := parsePage(raw); err == nil {
			t.Fatalf("接受了非法分页 %q", raw)
		}
	}
}

func TestShareValidation(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	whole, doc, bad := "", strings.Repeat("a", 32), "ref"
	validUntil := now.Add(time.Hour).In(time.FixedZone("CST", 8*3600))
	valid := []createRequest{
		{NodeID: &whole, Mode: "public", Fixed: true},
		{NodeID: &doc, Mode: "password", Password: "访问", ExpiresAt: &validUntil, MaxVisits: 1},
		{NodeID: &doc, Mode: "members", MemberNames: []string{"张三", " 李四 "}},
	}
	for i := range valid {
		if err := valid[i].validate(now); err != nil {
			t.Fatalf("合法规则 %d: %v", i, err)
		}
	}
	if got := valid[1].ExpiresAt; !got.Equal(validUntil) || got.Location() != time.UTC {
		t.Fatalf("失效时间转换失败 %v", got)
	}
	if valid[2].MemberNames[1] != "李四" {
		t.Fatal("账号名未清除前后空白")
	}
	for i, in := range []createRequest{
		{Mode: "public"},
		{Mode: "public", NodeID: &bad},
		{Mode: "public", NodeID: &doc, ExpiresAt: &now},
		{Mode: "public", NodeID: &doc, MaxVisits: -1},
		{Mode: "public", NodeID: &whole, MemberNames: []string{"甲"}},
		{Mode: "public", NodeID: &whole, Password: "123456"},
		{Mode: "password", NodeID: &doc, Password: "12345"},
		{Mode: "password", NodeID: &doc, Password: strings.Repeat("页", 25)},
		{Mode: "password", NodeID: &doc, Password: "      "},
		{Mode: "members", NodeID: &doc, MemberNames: []string{}},
		{Mode: "members", NodeID: &doc, MemberNames: []string{"张三", " 张三"}},
		{Mode: "members", NodeID: &doc, MemberNames: []string{"张\n三"}},
		{Mode: "members", NodeID: &doc, MemberNames: make([]string, 101)},
		{Mode: "", NodeID: &doc},
	} {
		if err := in.validate(now); err == nil {
			t.Fatalf("未拒绝错误规则 %d", i)
		}
	}
}

func TestSharePassword(t *testing.T) {
	const secret = "访问口令 🌱"
	hash, err := hashPassword(secret)
	if err != nil {
		t.Fatal(err)
	}
	if len(hash) != 48 || !verifyPassword(hash, secret) || verifyPassword(hash, "错误口令") || verifyPassword(hash[:32], secret) || verifyPassword(nil, "") {
		t.Fatal("口令校验错误")
	}
}

func TestShareStatus(t *testing.T) {
	now := time.Now().UTC()
	row := linkRow{Link: linkRecord{Token: strings.Repeat("a", 64), PasswordHash: []byte("private-password-hash"), Mode: "password", Visits: 1}, Available: true}
	assert := func(want string, visible bool) {
		t.Helper()
		summary := row.summary(now, nil)
		if summary.Status != want || (summary.Token != "") != visible || summary.MemberNames == nil {
			t.Fatalf("链接状态 %s，实际 %s", want, summary.Status)
		}
		body, err := json.Marshal(summary)
		if err != nil || strings.Contains(strings.ToLower(string(body)), "passwordhash") {
			t.Fatal("管理列表泄露口令字段")
		}
	}
	assert("active", true)
	row.Available = false
	assert("unavailable", false)
	row.Link.MaxVisits = 1
	assert("exhausted", false)
	row.Link.ExpiresAt = &now
	assert("expired", false)
	row.Link.Revoked = true
	assert("revoked", false)
}
