package connector

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"
	"yechuan/internal/core"
	"yechuan/internal/storage"
	"yechuan/internal/team"
)

const waiting = "needs_confirmation"

var opFormat = regexp.MustCompile(`^[A-Za-z0-9_-]{8,96}$`)

type invocation struct {
	token, tool, rid, base string
	open, write            bool
	input                  Request
}

func fingerprint(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// 客户端的 JSON-RPC ID 可以循环使用，只有显式业务操作号参与写入去重。
func (i invocation) execute(ctx context.Context, db *gorm.DB) (Result, error) {
	ctx, batch := storage.Begin(ctx)
	committing, committed := false, false
	defer func() { batch.Finish(committing, committed) }()
	var result Result
	var problem error
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		u, c, err := Verify(ctx, tx, i.token, i.open, i.write, i.tool == "get_context")
		if err != nil {
			return err
		}
		if i.tool == "" {
			return nil
		}
		now := time.Now().UTC()
		e := event{ID: core.ID(), GrantID: c.ID, GrantVersion: c.Version, Connection: c.Name, UID: u.ID, User: u.Name, Tool: i.tool, Key: core.ID(), Created: now, Expires: now.Add(15 * time.Minute), RequestID: i.rid}
		// 将业务写与失败轨迹分开。部分附件或版本写入失败时回滚全部业务变更，保留限流与无敏感内容的操作结果。
		if err := tx.SavePoint("tool_start").Error; err != nil {
			return err
		}
		result, problem = i.invoke(ctx, tx, u, c, &e)
		if problem != nil {
			if i.tool == "get_context" {
				return problem
			}
			if err := tx.RollbackTo("tool_start").Error; err != nil {
				return err
			}
			e.Code, _ = core.PublicProblem(problem)
			e.State = "failed"
			e.Key = core.ID()
		} else {
			e.State = result.State
			// 查询与幂等重试本身是一次成功读取，不能将原提案复制到待确认队列。
			if e.Tool == "get_operation" {
				e.State = "ok"
			}
			if e.State == "" {
				e.State = "ok"
				result.State = "ok"
			}
			e.Redactions = result.Redactions
			e.Version = result.Version
			e.Action = result.Action
			if i.write && e.State != "needs_choice" {
				if err := batch.Upload(ctx); err != nil {
					return err
				}
			}
		}
		e.Elapsed = time.Since(now).Milliseconds()
		if err := writeEvent(ctx, tx, e); err != nil {
			return err
		}
		committing = problem == nil
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return Result{}, err
	}
	committed = problem == nil
	if problem != nil {
		return Result{}, problem
	}
	return result, nil
}

func pickTarget(c Connection, in Request) (Target, string) {
	t, template := c.Destination, c.TemplateID
	for _, rule := range c.Rules {
		if in.Project != "" && strings.EqualFold(strings.TrimSpace(in.Project), rule.Project) {
			t = rule.Target
			if rule.TemplateID != "" {
				template = rule.TemplateID
			}
			break
		}
	}
	// 显式选择只接受自洽的一组标识，缺少空间或文集时不回落到个人空间。
	if in.SpaceID != "" || in.BookID != "" || in.ParentID != "" {
		t = Target{SpaceID: in.SpaceID, BookID: in.BookID, ParentID: in.ParentID}
	}
	return t, template
}
func contextInfo(ctx context.Context, tx *gorm.DB, u core.User, c Connection, in Request, tool string) (Result, error) {
	t, tid := pickTarget(c, in)
	templates, err := Templates(ctx, tx, u.ID)
	if err != nil {
		return Result{}, err
	}
	allowed := []Template{}
	for _, item := range templates {
		if item.ID == c.TemplateID || slices.ContainsFunc(c.Rules, func(r Rule) bool { return r.TemplateID == item.ID }) {
			allowed = append(allowed, item)
		}
	}
	if tool == "list_templates" {
		return Result{State: "ok", Data: allowed}, nil
	}
	locs, err := grantLocations(ctx, tx, u, c)
	if err != nil {
		return Result{}, err
	}
	options := []Location{}
	var current *Location
	for _, loc := range locs {
		if loc.Target == t {
			current = &loc
		}
		if slices.Contains(c.Scopes, loc.Target) {
			options = append(options, loc)
		}
	}
	return Result{State: "ok", Data: map[string]any{"account": safeLabel(u.Name), "connection": safeLabel(c.Name), "locations": options, "destination": current, "templateId": tid, "templates": allowed, "smart": c.Smart, "expiresAt": c.ExpiresAt}}, nil
}
func (i invocation) invoke(ctx context.Context, tx *gorm.DB, u core.User, c Connection, e *event) (Result, error) {
	in := i.input
	switch i.tool {
	case "get_context", "list_books", "list_templates":
		return contextInfo(ctx, tx, u, c, in, i.tool)
	}
	if i.write || i.tool == "get_operation" {
		if !opFormat.MatchString(in.OperationID) {
			return Result{}, grantInvalid("请提供独立的 8 至 96 位业务操作号 operationId，建议使用 UUID")
		}
		key := fingerprint(in.OperationID)
		digest := fingerprint([]any{i.tool, in})
		prior, err := findEvent(ctx, tx, event{GrantID: c.ID, Key: key}, false)
		if err != nil {
			return Result{}, err
		}
		if prior.ID != "" {
			if i.write && digest != prior.Digest {
				return Result{}, core.Error(409, "operation_conflict", "操作号已用于其他内容，请重新核对")
			}
			if i.write {
				e.Tool = "get_operation"
			}
			return replay(ctx, tx, u, c, prior, i.base, in.OperationID)
		}
		if !i.write {
			return Result{}, core.Error(404, "operation_unknown", "未找到操作回执，请核对连接和操作号")
		}
		e.Key = key
		e.Digest = digest
	}
	t, _ := pickTarget(c, in)
	if !core.ValidID(t.SpaceID) || !core.ValidID(t.BookID) || (t.ParentID != "" && !core.ValidID(t.ParentID)) {
		return Result{}, grantInvalid("请提供有效的空间和文集，或配置默认保存位置")
	}
	in.SpaceID, in.BookID, in.ParentID = t.SpaceID, t.BookID, t.ParentID
	ctx = core.WithSpace(ctx, t.SpaceID)
	perms, err := Effective(ctx, tx, u, c, t.SpaceID, t.BookID)
	if err != nil {
		return Result{}, err
	}
	c.Permissions = perms
	e.SpaceID, e.BookID, e.ParentID = t.SpaceID, t.BookID, t.ParentID
	if i.tool == "upload_asset" {
		if !slices.Contains(perms, "upload") {
			return Result{}, grantDenied()
		}
		if _, err = RunDocument(ctx, tx, u, c, "check_target", Request{SpaceID: t.SpaceID, BookID: t.BookID, ParentID: t.ParentID}, nil, true); err != nil {
			return Result{}, err
		}
		a, count, err := SanitizeAsset(Asset{in.Name, in.Data})
		if err != nil {
			return Result{}, err
		}
		e.AssetID = core.ID()
		e.Attachments = 1
		payload, err := json.Marshal(a)
		if err != nil {
			return Result{}, err
		}
		if err = putStage(ctx, tx, *e, e.AssetID, "file", payload); err != nil {
			return Result{}, err
		}
		return Result{State: "staged", Redactions: count, OperationID: in.OperationID, Data: map[string]any{"assetId": e.AssetID, "expiresAt": e.Expires}}, nil
	}
	var assets []Asset
	if len(in.AssetIDs) > 0 {
		if len(in.AssetIDs) > 5 || !slices.Contains(perms, "upload") || (i.tool != "save_record" && i.tool != "append_document") {
			return Result{}, grantInvalid("附件仅支持新建或追加，单次最多 5 个")
		}
		seen := map[string]bool{}
		for _, id := range in.AssetIDs {
			if !core.ValidID(id) || seen[id] {
				return Result{}, grantInvalid("附件标识无效或重复")
			}
			seen[id] = true
			payload, err := getStage(ctx, tx, *e, id, "file")
			if err != nil {
				return Result{}, err
			}
			var a Asset
			if err = json.Unmarshal(payload, &a); err != nil {
				return Result{}, err
			}
			assets = append(assets, a)
		}
	}
	res, err := RunDocument(ctx, tx, u, c, i.tool, in, assets, false)
	if err != nil {
		return Result{}, err
	}
	// 跨空间调用按实际落库的目标计费。此时仍持有空间锁，超额会回滚版本和资源引用。
	if res.State == "saved" {
		if err := team.CheckQuota(ctx, tx, u.ID); err != nil {
			return Result{}, err
		}
	}
	if res.State == "needs_choice" {
		e.Key = core.ID()
		return res, nil
	}
	e.NodeID = res.NodeID
	e.Attachments = len(assets)
	if res.State == waiting {
		if parent, ok := res.Data.(string); ok {
			e.ParentID = parent
		}
		if res.NodeID != in.NodeID || res.Version != in.Version {
			return Result{}, expired()
		}
		if i.tool == "prepare_publish" {
			impact, err := shareImpact(ctx, tx, *e)
			if err != nil {
				return Result{}, err
			}
			e.Impact = impact.digest
		}
		p := draft{BeforeTitle: res.BeforeTitle, BeforeBody: res.BeforeBody, Title: res.Title, Body: res.Body, OriginalPublished: res.Published}
		payload, err := json.Marshal(p)
		if err != nil {
			return Result{}, err
		}
		if err = putStage(ctx, tx, *e, e.ID, "proposal", payload); err != nil {
			return Result{}, err
		}
		// 提案正文只在登录页核对，不能随外部回执泄露。
		res.Title = ""
		res.Body = ""
		res.Data = nil
	}
	for _, id := range in.AssetIDs {
		if err = dropStage(ctx, tx, id); err != nil {
			return Result{}, err
		}
	}
	res.link(i.base, *e, in.OperationID)
	return res, nil
}
func (r *Result) link(base string, e event, op string) {
	r.SpaceID = e.SpaceID
	r.BookID = e.BookID
	r.Team = e.UID != e.SpaceID
	r.OperationID = op
	if r.State == waiting {
		r.URL = base + "/#account/review/" + e.ID
	} else if r.NodeID != "" {
		r.URL = base + "/?space=" + e.SpaceID + "#book/" + e.BookID + "/" + r.NodeID
	}
}
func replay(ctx context.Context, tx *gorm.DB, u core.User, c Connection, e event, base, op string) (Result, error) {
	ctx = core.WithSpace(ctx, e.SpaceID)
	perms, err := Effective(ctx, tx, u, c, e.SpaceID, e.BookID)
	if err != nil {
		return Result{}, err
	}
	if e.GrantVersion != c.Version {
		return Result{}, expired()
	}
	c.Permissions = perms
	_, err = RunDocument(ctx, tx, u, c, "check_target", Request{SpaceID: e.SpaceID, BookID: e.BookID, ParentID: e.ParentID, NodeID: e.NodeID}, nil, true)
	if err != nil {
		return Result{}, err
	}
	r := Result{State: e.State, Action: e.Action, Version: e.Version, NodeID: e.NodeID, Redactions: e.Redactions}
	if e.AssetID != "" {
		if _, err = getStage(ctx, tx, e, e.AssetID, "file"); err != nil {
			return Result{}, err
		}
		r.Data = map[string]any{"assetId": e.AssetID, "expiresAt": e.Expires}
	}
	r.link(base, e, op)
	return r, nil
}
