package aiadmin

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"yechuan/internal/aiprovider"
	"yechuan/internal/core"
)

func TestRevisionBinding(t *testing.T) {
	r := rules{platform: policyView{Enabled: true, Version: 1}, space: settings{Enabled: true, Version: 1, SpaceID: core.ID()},
		member: restriction{Enabled: true, TargetID: core.ID()}, book: restriction{Enabled: true, TargetID: core.ID()}}
	rev := r.revision()
	if len(rev) != 64 || r.check(rev, false) != nil {
		t.Fatal("确认绑定无效")
	}
	for _, change := range []func(*rules){
		func(r *rules) { r.space.SpaceID = core.ID() },
		func(r *rules) { r.member.TargetID = core.ID() },
		func(r *rules) { r.book.TargetID = core.ID() },
		func(r *rules) { r.platform.Version++ },
		func(r *rules) { r.space.Version++ },
		func(r *rules) { r.member.Version++ },
		func(r *rules) { r.book.Version++ },
	} {
		updated := r
		change(&updated)
		wantCode(t, updated.check(rev, false), "ai_policy_changed")
	}
	wantCode(t, r.check("", false), "ai_policy_changed")
	r.book.Enabled = false
	wantCode(t, r.check(rev, false), "ai_book_disabled")
	r.member.Enabled = false
	wantCode(t, r.check(rev, false), "ai_member_disabled")
	wantCode(t, r.check("", true), "ai_member_disabled")
	r.space.Enabled = false
	wantCode(t, r.check(rev, false), "ai_space_disabled")
	r.member.Enabled = true
	if r.check("", true) != nil {
		t.Fatal("空间开启前应可发送固定连接测试文本")
	}
	r.platform.Enabled = false
	wantCode(t, r.check("", true), "ai_disabled")
	wantCode(t, r.check(rev, false), "ai_disabled")
}

func TestUsagePeriods(t *testing.T) {
	// 本地已跨入三月，额度按 UTC 的闰年二月计算。
	day, month := starts(time.Date(2024, 3, 1, 1, 0, 0, 0, time.FixedZone("UTC+8", 8*3600)))
	if day.Format(time.DateOnly) != "2024-02-29" || month.Format(time.DateOnly) != "2024-02-01" || day.Location() != time.UTC {
		t.Fatal("额度应按 UTC 自然日和自然月统计")
	}
	used := periodCount{Today: 2, Month: 3}
	if !exhaustedUntil(used, 0, 0, day, month).IsZero() || !exhaustedUntil(used, 3, 4, day, month).IsZero() {
		t.Fatal("未超额度")
	}
	if exhaustedUntil(used, 2, 0, day, month).Format(time.DateOnly) != "2024-03-01" {
		t.Fatal("日额度恢复时间有误")
	}
	if exhaustedUntil(used, 2, 3, month, month).Format(time.DateOnly) != "2024-03-01" {
		t.Fatal("月额度应覆盖日额度的恢复时间")
	}
}

func TestSettlement(t *testing.T) {
	known := settlement(time.Second, aiprovider.Usage{Known: true, InputTokens: 0, OutputTokens: 4}, "success")
	if known["input_tokens"] != 0 || known["output_tokens"] != 4 || known["duration_ms"] != int64(1000) || known["status"] != "success" {
		t.Fatal(known)
	}
	for _, usage := range []aiprovider.Usage{{InputTokens: 1}, {Known: true, InputTokens: -1}} {
		unknown := settlement(time.Second, usage, "ai_timeout")
		if unknown["input_tokens"] != nil || unknown["output_tokens"] != nil || unknown["status"] != "ai_timeout" {
			t.Fatal(unknown)
		}
	}
	for _, code := range []string{"", "running", "模型异常及私密内容", "https://example.com/private"} {
		if settlement(time.Second, aiprovider.Usage{}, code)["status"] != "internal_error" {
			t.Fatal("未过滤异常内容")
		}
	}
	raw, err := json.Marshal(callView{})
	if err != nil || !strings.Contains(string(raw), `"inputTokens":null`) || !strings.Contains(string(raw), `"outputTokens":null`) {
		t.Fatal("未知用量不得表示为 0")
	}
}

func TestUnauthorizedScopesAndPayload(t *testing.T) {
	user := core.User{ID: core.ID()}
	_, err := platformSettings(t.Context(), nil, user, nil)
	wantCode(t, err, "ai_forbidden")
	_, err = usage(t.Context(), nil, user, "platform", 1, 1)
	wantCode(t, err, "ai_forbidden")
	_, err = usage(t.Context(), nil, user, "other", 1, 1)
	wantCode(t, err, "invalid_ai_scope")
	_, err = manageRestriction(t.Context(), nil, user.ID, "member", core.ID(), nil)
	wantCode(t, err, "ai_forbidden")
	c := &gin.Context{Request: httptest.NewRequest("GET", "/ai/usage?pageSize=101", nil)}
	_, err = usageHandler(c, nil, user)
	wantCode(t, err, "invalid_page")
	c.Request = httptest.NewRequest("POST", "/ai/settings/test", strings.NewReader(`{"version":1,"prompt":"正文"}`))
	_, err = edit[testInput](c)
	wantCode(t, err, "invalid_json")
	c.Request = httptest.NewRequest("POST", "/ai/settings", strings.NewReader(`{"enabled":false,"version":0,"spaceId":"other"}`))
	_, err = edit[settingsInput](c)
	wantCode(t, err, "invalid_json")
}
