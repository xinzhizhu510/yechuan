package aiadmin

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"gorm.io/gorm"

	"yechuan/internal/aiprovider"
	"yechuan/internal/core"
)

const maxLifetime = 2 * time.Minute

// Lease 只在已提交的预留事务之后交给模型客户端，不在该事务里等待网络。
type Lease struct {
	ID     string            `json:"-"`
	Config aiprovider.Config `json:"-"`
	start  time.Time
}

func starts(now time.Time) (day, month time.Time) {
	y, m, d := now.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC), time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
}

func exhaustedUntil(used periodCount, daily, monthly int, day, month time.Time) time.Time {
	if monthly > 0 && used.Month >= monthly {
		return month.AddDate(0, 1, 0)
	} else if daily > 0 && used.Today >= daily {
		return day.AddDate(0, 0, 1)
	}
	return time.Time{}
}

func (r rules) checkCapacity(ctx context.Context, tx *gorm.DB, now time.Time) error {
	active, err := countRunning(ctx, tx, r.member.TargetID, now)
	if err != nil {
		return err
	}
	if active.Mine > 0 || active.Total >= r.platform.Concurrency {
		return core.Error(429, "ai_busy", "已有 AI 调用正在进行或全站并发已满，请稍后重试")
	}
	day, month := starts(now)
	var next time.Time
	for _, scope := range []struct {
		space          string
		daily, monthly int
	}{
		{"", r.platform.DailyLimit, r.platform.MonthlyLimit},
		{r.space.SpaceID, r.space.DailyLimit, r.space.MonthlyLimit},
	} {
		if scope.daily == 0 && scope.monthly == 0 {
			continue
		}
		used, err := countPeriod(ctx, tx, scope.space, day, month)
		if err != nil {
			return err
		}
		if reset := exhaustedUntil(used, scope.daily, scope.monthly, day, month); reset.After(next) {
			next = reset
		}
	}
	if !next.IsZero() {
		return core.Error(429, "ai_quota", fmt.Sprintf("AI 剩余额度为 0，%s 恢复", next.Format("2006-01-02 15:04 UTC")))
	}
	return nil
}

var (
	actionPattern  = regexp.MustCompile("^[A-Za-z][A-Za-z0-9_-]{0,47}$")
	codePattern    = regexp.MustCompile("^[a-z][a-z0-9_]{0,63}$")
	requestPattern = regexp.MustCompile("^[a-f0-9]{24}$")
)

func (r rules) reserve(ctx context.Context, tx *gorm.DB, action, requestID string) (Lease, error) {
	var lease Lease
	if !actionPattern.MatchString(action) {
		return lease, core.Error(400, "invalid_ai_action", "请选择有效的 AI 操作")
	}
	if !requestPattern.MatchString(requestID) {
		requestID = ""
	}
	config, err := r.space.config()
	if err != nil {
		return lease, err
	}
	now := time.Now().UTC()
	if err := r.checkCapacity(ctx, tx, now); err != nil {
		return lease, err
	}
	c := callView{ID: core.ID(), RequestID: requestID, UserID: r.member.TargetID, SpaceID: r.space.SpaceID, Model: config.Model,
		Action: action, Status: "running", StartedAt: now}
	if err := recordCall(ctx, tx, c); err != nil {
		return lease, err
	}
	return Lease{ID: c.ID, Config: config, start: now}, nil
}

func Reserve(ctx context.Context, tx *gorm.DB, uid, bookID, action, revision, requestID string) (Lease, error) {
	r, err := loadRules(ctx, tx, uid, bookID, true)
	if err != nil {
		return Lease{}, err
	}
	if err := r.check(revision, false); err != nil {
		return Lease{}, err
	}
	return r.reserve(ctx, tx, action, requestID)
}

func reserveTest(ctx context.Context, tx *gorm.DB, uid string, version *uint32, requestID string) (Lease, error) {
	if err := requireOwner(ctx, tx, uid, true); err != nil {
		return Lease{}, err
	}
	r, err := loadRules(ctx, tx, uid, "", true)
	if err != nil {
		return Lease{}, err
	}
	if version == nil || *version != r.space.Version {
		return Lease{}, changedPolicy()
	}
	if err := r.check("", true); err != nil {
		return Lease{}, err
	}
	return r.reserve(ctx, tx, "test", requestID)
}

func settlement(duration time.Duration, usage aiprovider.Usage, code string) map[string]any {
	if !codePattern.MatchString(code) || code == "running" {
		code = "internal_error"
	}
	fields := map[string]any{"status": code, "duration_ms": max(duration.Milliseconds(), 0)}
	if usage.Known && usage.InputTokens >= 0 && usage.OutputTokens >= 0 {
		fields["input_tokens"] = usage.InputTokens
		fields["output_tokens"] = usage.OutputTokens
	}
	return fields
}

func Finish(ctx context.Context, db *gorm.DB, lease Lease, usage aiprovider.Usage, code string) error {
	// 客户端断开也必须独立结算并释放并发，使用短超时而非复用已取消的请求。
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return settleCall(finish, db, lease.ID, settlement(time.Since(lease.start), usage, code))
}

func usage(ctx context.Context, tx *gorm.DB, u core.User, scope string, page, size int) (usageView, error) {
	space, user := core.SpaceID(ctx, u.ID), u.ID
	switch scope {
	case "platform":
		if !u.Admin {
			return usageView{}, forbidden()
		}
		space, user = "", ""
	case "mine", "space":
		role, err := spaceRole(ctx, tx, user, false)
		if err != nil {
			return usageView{}, err
		}
		if scope == "space" {
			if role != "owner" && role != "admin" {
				return usageView{}, forbidden()
			}
			user = ""
		}
	default:
		return usageView{}, core.Error(400, "invalid_ai_scope", "请选择有效的用量范围")
	}
	return queryUsage(ctx, tx, space, user, page, size, time.Now().UTC())
}
