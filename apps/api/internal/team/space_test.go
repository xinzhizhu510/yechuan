package team

import (
	"encoding/json"
	"strings"
	"testing"

	"yechuan/internal/core"
)

func TestSpaceCreationAndRoleBoundaries(t *testing.T) {
	for _, tc := range []struct{ admin, eligible, enabled, allowed bool }{
		{false, false, false, false}, {true, false, false, true}, {false, true, false, false}, {false, false, true, false}, {false, true, true, true},
	} {
		if mayCreateTeam(core.User{Admin: tc.admin, CanCreate: tc.eligible}, accountPolicy{AllowTeams: tc.enabled}) != tc.allowed {
			t.Errorf("错误的团队创建权限 %+v", tc)
		}
	}
	for _, tc := range []struct {
		actor, current, action, role string
		allowed                      bool
	}{
		{"owner", "owner", "remove", "", false}, {"admin", "owner", "suspend", "", false},
		{"member", "member", "remove", "", false}, {"admin", "admin", "remove", "", false},
		{"admin", "member", "update", "admin", false}, {"owner", "member", "update", "owner", false},
		{"owner", "member", "update", "admin", true}, {"admin", "member", "suspend", "", true},
		{"owner", "admin", "update", "member", true}, {"owner", "member", "resume", "", false},
	} {
		member := spaceMember{Role: tc.current, Status: "active", Version: 1}
		req := spaceMemberChange{Action: tc.action, Role: tc.role, Version: 1}
		if (allowedMemberChange(tc.actor, member, req) == nil) != tc.allowed {
			t.Errorf("错误的成员变更权限 %+v", tc)
		}
	}
}

func TestSpaceSettingsAndSearch(t *testing.T) {
	title := "  我的团队🌱  "
	off := false
	fields := spaceSettings{Name: &title, AllowShare: &off, AllowCodes: &off}
	if fields.validate(true) != nil || *fields.Name != "我的团队🌱" {
		t.Fatal("未正确处理团队名称")
	}
	row := teamValues(fields)
	if row["allow_share"] != false || row["allow_codes"] != false || len(row) != 3 {
		t.Fatalf("错误写入空值或漏掉关闭开关 %v", row)
	}
	for _, name := range []string{"  ", "单", "控制\n字符", strings.Repeat("字", 41)} {
		p := spaceSettings{Name: &name}
		if p.validate(true) == nil {
			t.Errorf("不应允许名称 %q", name)
		}
	}
	q, err := parseSpaceQuery("keyword=团队&from=2024-02-29&to=2025-01-01")
	if err != nil || q.Page != 1 || q.Size != 20 || q.Keyword != "团队" {
		t.Fatal("条件与默认分页异常")
	}
	for _, raw := range []string{"from=2025-02-29", "from=2026-01-01&to=2025-01-02", "userId=abc", "pageSize=101"} {
		if _, err := parseSpaceQuery(raw); err == nil {
			t.Errorf("无效查询 %q", raw)
		}
	}
}

func TestSpaceInvitationLimits(t *testing.T) {
	var p spaceInvitation
	if p.validate(true) != nil || p.Kind != "review" || p.Seats != 1 || p.Days != 7 {
		t.Fatal("默认邀请未启用审批、人数或有效期限制")
	}
	if p.validate(false) == nil {
		t.Fatal("持码邀请已关闭仍允许签发")
	}
	target := spaceInvitation{Kind: "target", Name: "  林乔 ", Days: 1}
	if target.validate(false) != nil || target.Name != "林乔" {
		t.Fatal("定向邀请异常")
	}
	for _, bad := range []spaceInvitation{{Kind: "target"}, {Kind: "target", Name: "账号", Seats: 2}, {Kind: "direct", Seats: 2}, {Kind: "review", Seats: 1001}, {Kind: "review", Days: 3}, {Kind: "admin"}, {Kind: "direct", Name: "不应填写"}} {
		if bad.validate(true) == nil {
			t.Errorf("接受了非法邀请 %+v", bad)
		}
	}
	raw, err := json.Marshal(spaceInvite{TargetID: "目标用户身份"})
	if err != nil || strings.Contains(string(raw), "目标用户身份") {
		t.Fatal("公开邀请泄露定向账号")
	}
}

func TestSpaceTransferBoundaries(t *testing.T) {
	actor, target := core.ID(), core.ID()
	book := spaceBookInput{ID: core.ID(), Version: 1}
	good := spaceTransferInput{Kind: "books", TargetID: target, Books: []spaceBookInput{book}}
	if good.validate(actor, "member") != nil {
		t.Fatal("普通成员应能交接本人负责的文集")
	}
	for _, bad := range []spaceTransferInput{
		{Kind: "books", TargetID: actor, Books: good.Books}, {Kind: "owner", TargetID: target}, {Kind: "books", TargetID: target, Books: []spaceBookInput{book, book}},
		{Kind: "books", TargetID: target}, {Kind: "books", TargetID: target, Books: []spaceBookInput{{ID: book.ID, Version: 0}}},
	} {
		if bad.validate(actor, "member") == nil {
			t.Fatalf("接收了无效交接 %+v", bad)
		}
	}
}
