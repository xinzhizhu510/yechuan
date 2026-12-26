package assist

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"yechuan/internal/aiadmin"
	"yechuan/internal/aimarkdown"
	"yechuan/internal/core"
	"yechuan/internal/library"
	"yechuan/internal/team"
)

type work struct {
	target
	in                 input
	doc                document
	start, end, cursor int
	preview            preview
	protected          *aimarkdown.Protected
	layout             *aimarkdown.LayoutPlan
	layoutText         string
	maskOnly           bool
	binding            string
}

// 预览和采纳凭证只带到期时间及签名。进程重启后必须重新预览。
var ticketKey = []byte(rand.Text())

func sign(values ...any) string {
	m := hmac.New(sha256.New, ticketKey)
	_ = json.NewEncoder(m).Encode(values)
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (w *work) issue(kind string, c candidate) (string, int64) {
	expires := time.Now().Add(15 * time.Minute).Unix()
	return strconv.FormatInt(expires, 10) + "." + sign(kind, w.binding, expires, c), expires
}

func (w *work) verify(kind, token string, c candidate) error {
	left, right, ok := strings.Cut(token, ".")
	expires, err := strconv.ParseInt(left, 10, 64)
	if !ok || err != nil || expires <= time.Now().Unix() || !hmac.Equal([]byte(right), []byte(sign(kind, w.binding, expires, c))) {
		return core.Error(409, "ai_confirmation_changed", "预览、设置或候选已变化或过期，请重新确认")
	}
	return nil
}

func (t target) prepare(ctx context.Context, tx *gorm.DB, in input) (*work, error) {
	if err := in.validate(); err != nil {
		return nil, err
	}
	doc, refs, err := t.load(ctx, tx, in, true)
	if err != nil {
		return nil, err
	}
	w := &work{target: t, in: in, doc: doc}
	if err = w.selectText(); err != nil {
		return nil, err
	}
	if in.Action != "normalize" {
		service, err := aiadmin.Status(ctx, tx, t.uid, t.book)
		if err != nil {
			return nil, err
		}
		if !service.Enabled {
			return nil, core.Error(403, service.Reason, "当前空间、文集或账号无法使用该 AI 服务")
		}
		w.preview.Service = service
	}
	if err = w.prompt(refs); err != nil {
		return nil, err
	}
	versions := []int{doc.BookVersion}
	for _, ref := range refs {
		versions = append(versions, ref.BookVersion)
	}
	w.binding = sign(core.ScopeKey(ctx, t.uid), t.session, t.book, t.node, in, versions, w.preview)
	return w, nil
}

// 所有外发及采纳入口都在文集锁之后获取策略锁，再检查来源文集的禁用状态。
func (w *work) check(ctx context.Context, tx *gorm.DB) error {
	if w.in.Action == "normalize" {
		return nil
	}
	if err := aiadmin.Check(ctx, tx, w.uid, w.book, w.preview.Service.Revision); err != nil {
		return err
	}
	for _, ref := range w.in.References {
		if err := aiadmin.AllowReference(ctx, tx, w.uid, ref.Book); err != nil {
			return err
		}
	}
	return nil
}

func (t target) adopt(ctx context.Context, tx *gorm.DB, in adoption, save bool) (draft, error) {
	if save && !in.Confirmed {
		return draft{}, invalid("请先确认采纳建议")
	}
	w, err := t.prepare(ctx, tx, in.Input)
	if err != nil {
		return draft{}, err
	}
	if err = w.verify("apply", in.Ticket, in.Candidate); err != nil {
		return draft{}, err
	}
	if err = w.check(ctx, tx); err != nil {
		return draft{}, err
	}
	d, err := w.merge(in)
	if err != nil || !save {
		return d, err
	}
	d.Version, err = library.ApplyAssistantDraft(ctx, tx, t.uid, t.book, t.node, w.in.Version, d.Title, d.Body)
	if err != nil {
		return draft{}, err
	}
	if err = team.CheckQuota(ctx, tx, t.uid); err != nil {
		return draft{}, err
	}
	return d, core.Audit(ctx, tx, t.uid, "ai."+w.in.Action, t.book, t.node)
}
