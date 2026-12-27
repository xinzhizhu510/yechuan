package connector

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestGrantTokenAndStatus(t *testing.T) {
	token, hash := newGrantToken()
	if !strings.HasPrefix(token, grantPrefix) || len(hash) != 32 || !bytes.Equal(hash, grantDigest(token)) {
		t.Fatal("签发的令牌不能通过摘要校验")
	}
	if grantDigest(token+"x") != nil || grantDigest(token[len(grantPrefix):]) != nil {
		t.Fatal("令牌格式校验失败")
	}
	next, newHash := newGrantToken()
	if next == token || bytes.Equal(hash, newHash) {
		t.Fatal("不同设备令牌必须独立")
	}
	now := time.Now().UTC()
	row := grantRecord{ID: "account-device", Version: 2, Now: now, ExpiresAt: now.Add(time.Minute), TokenHash: hash}
	c := row.value()
	if c.Status != "pending" || !row.available() {
		t.Fatal(c.Status)
	}
	data, err := json.Marshal(c)
	if err != nil || strings.Contains(strings.ToLower(string(data)), "token") {
		t.Fatal("连接详情不应包含令牌")
	}
	row.Verified = true
	if row.value().Status != "active" {
		t.Fatal("已验证的连接状态异常")
	}
	row.Paused = true
	if row.available() || row.value().Status != "paused" {
		t.Fatal("停用失败")
	}
	row.Paused = false
	row.Now = row.ExpiresAt
	if row.available() || row.value().Status != "expired" {
		t.Fatal("超过有效期仍可调用")
	}
	row.TokenHash = nil
	if row.available() || row.value().Status != "revoked" {
		t.Fatal("撤销失败")
	}
}

func TestGrantQuotaPerWindow(t *testing.T) {
	p := initialGrantPolicy()
	p.Rate, p.WriteRate = 2, 1
	row := grantRecord{Now: time.Unix(180, 0)}
	if row.consume(p, true) != nil || row.consume(p, true) == nil || row.consume(p, false) != nil || row.consume(p, false) == nil {
		t.Fatal("总额和写入上限须同时生效")
	}
	row.Now = row.Now.Add(time.Minute)
	if row.consume(p, true) != nil || row.RateWrites != 1 || row.RateCalls != 1 {
		t.Fatal("跨分钟配额未重置")
	}
}

func TestGrantPolicyValidation(t *testing.T) {
	p := initialGrantPolicy()
	if p.Enabled || p.OpenAPI || validateGrantPolicy(p, true) != nil {
		t.Fatal("启用外部助手须显式授权")
	}
	p.WriteRate = p.Rate + 1
	if validateGrantPolicy(p, true) == nil {
		t.Fatal("写入频次超过总上限")
	}
	p = initialGrantPolicy()
	p.Permissions = []string{"read", "read"}
	if validateGrantPolicy(p, false) == nil {
		t.Fatal("重复权限")
	}
	p.Permissions = []string{"approve"}
	if validateGrantPolicy(p, false) == nil {
		t.Fatal("不能授予未支持的能力")
	}
	if got := grantIntersection([]string{"read", "create", "search", "upload"}, []string{"read", "create"}, true); !slices.Equal(got, []string{"read"}) {
		t.Fatal(got)
	}
	p.Users, p.Books = []string{"user-a"}, []string{"book-a"}
	if p.permits("user-a", "book-b") || p.permits("user-b", "book-a") || !p.permits("user-a", "book-a") {
		t.Fatal("团队范围过滤不一致")
	}
}

func TestGrantScopeRoutingAndHiddenAncestors(t *testing.T) {
	root := Location{Target: Target{"personal", "book", ""}, Permissions: []string{"read", "create"}}
	rows := []grantNode{
		{ID: "folder", Title: "数据", Kind: "folder"},
		{ID: "hidden", Parent: "folder", Title: "", Kind: "doc"},
		{ID: "mysql", Parent: "hidden", Title: "MySQL", Kind: "folder"},
		{ID: "other", Title: "数据备份", Kind: "folder"},
		{ID: "cycle", Parent: "cycle", Title: "无效", Kind: "folder"},
	}
	all := folderLocations(root, rows)
	if len(all) != 3 || all[1].Path != "数据 / MySQL" || !slices.Equal(all[1].Ancestors, []string{"folder"}) {
		t.Fatal(all)
	}
	scope := Target{"personal", "book", "folder"}
	child := Target{"personal", "book", "mysql"}
	c := Connection{Name: "设备", Permissions: []string{"create"}, Scopes: []Target{scope}, Destination: child}
	all = append(all, root)
	if err := validateGrant(&c, all, builtinGrantTemplates); err != nil {
		t.Fatal(err)
	}
	if c.TemplateID != "issue" {
		t.Fatal("默认模板未填充")
	}
	for _, invalid := range []Target{{"personal", "book", "other"}, {"personal", "book", ""}, {"team", "book", "mysql"}, {"personal", "other", "mysql"}} {
		c.Destination = invalid
		if validateGrant(&c, all, builtinGrantTemplates) == nil {
			t.Fatalf("不能将内容写入未授权目录 %+v", invalid)
		}
	}
	c.Destination = child
	c.Rules = []Rule{{"TEST", scope, "issue"}, {"test", child, "issue"}}
	if validateGrant(&c, all, builtinGrantTemplates) == nil {
		t.Fatal("同名项目不能设置多条映射")
	}
	c.Permissions = []string{"read"}
	if err := validateGrant(&c, all, builtinGrantTemplates); err != nil || len(c.Rules) != 0 || c.Destination != (Target{}) {
		t.Fatal("只读连接应清理失效的写入规则")
	}
}

func TestExternalLocationsHideParentPaths(t *testing.T) {
	token, _ := newGrantToken()
	root := Location{Target: Target{"personal", "book", ""}, SpaceName: "个人空间", BookName: token}
	nodes := []grantNode{
		{ID: "outside", Title: "保密 / 资料", Kind: "folder"},
		{ID: "article", Parent: "outside", Title: "父文章", Kind: "doc"},
		{ID: "granted", Parent: "article", Title: "技术笔记", Kind: "folder"},
		{ID: "sub", Parent: "granted", Title: "MySQL", Kind: "folder"},
		{ID: "hidden", Parent: "outside", Title: "技术笔记", Kind: "folder"},
	}
	locations := externalLocations(root, nodes, []Target{{"personal", "book", "granted"}, {"team", "book", ""}})
	got, err := json.Marshal(locations)
	if err != nil || len(locations) != 2 || locations[0].Path != "技术笔记" || locations[1].Path != "技术笔记 / MySQL" {
		t.Fatalf("授权路径错误 %s", got)
	}
	for _, secret := range []string{"outside", "hidden", "article", "保密", "父文章", token} {
		if bytes.Contains(got, []byte(secret)) {
			t.Fatalf("泄露授权外字段 %s", secret)
		}
	}
}
