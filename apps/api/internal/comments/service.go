package comments

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"yechuan/internal/core"
	"yechuan/internal/team"
)

const (
	addReply = "reply"
	resolve  = "resolve"
	reopen   = "reopen"
)

type service struct {
	repo repository
	user core.User
}

func newService(ctx context.Context, tx *gorm.DB, u core.User, book, node string, write bool) (service, error) {
	role, _, err := team.Access(ctx, tx, u.ID, book, write)
	if err != nil {
		return service{}, err
	}
	repo := repository{tx: tx, book: book, node: node, editor: role == "owner" || role == "admin" || role == "editor"}
	if err := repo.loadDocument(ctx); err != nil {
		return service{}, err
	}
	return service{repo: repo, user: u}, nil
}

func missingDocument() error {
	return core.Error(404, "node_not_found", "文档不存在或无权查看")
}
func missingThread() error {
	return core.Error(404, "comment_not_found", "讨论不存在或无权查看")
}
func forbidden() error             { return core.Error(403, "comment_forbidden", "无权执行此讨论操作") }
func invalid(message string) error { return core.Error(400, "invalid_comment", message) }
func conflict() error {
	return core.Error(409, "comment_conflict", "讨论已更新，请刷新后再操作")
}

func content(raw string) (string, error) {
	text := strings.TrimSpace(raw)
	if text == "" || strings.ContainsRune(text, 0) || utf8.RuneCountInString(text) > 2000 {
		return "", invalid("评论内容应为 1 至 2000 个字符，不能包含空字符")
	}
	return text, nil
}

// CodeMirror 和浏览器的下标以 UTF-16 码元计数。只接受完整字符边界，不切开代理对。
// 按原文逐字符扫描，无需分配与整篇文档等长的 UTF-16 缓冲区。
func matchesAnchor(body string, a anchorInput) bool {
	if a.Start == nil || a.End == nil || *a.Start < 0 || *a.End <= *a.Start || a.Quote == "" || utf8.RuneCountInString(a.Quote) > 500 {
		return false
	}
	pos, start := 0, -1
	for offset, ch := range body {
		if pos == *a.Start {
			start = offset
		}
		if pos == *a.End {
			return start >= 0 && body[start:offset] == a.Quote
		}
		if pos > *a.End {
			return false
		}
		pos++
		if ch > 0xffff {
			pos++
		}
	}
	return pos == *a.End && start >= 0 && body[start:] == a.Quote
}

func (r repository) checkVersion(scope string, version int) error {
	if version < 1 {
		return invalid("请指定已保存的文档版本")
	}
	expected := r.doc.Published
	switch scope {
	case internal:
		if !r.editor {
			return forbidden()
		}
		expected = r.doc.Version
	case published:
	default:
		return invalid("请选择内部讨论或发布版讨论")
	}
	if version != expected {
		return core.Error(409, "document_conflict", "文档版本已变化，请刷新并重新核对评论位置")
	}
	return nil
}

func (s service) create(ctx context.Context, in createRequest) (thread, error) {
	var empty thread
	if err := s.repo.checkVersion(in.Scope, in.DocumentVersion); err != nil {
		return empty, err
	}
	text, err := content(in.Content)
	if err != nil {
		return empty, err
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	t := threadRecord{ID: core.ID(), NodeID: s.repo.node, AuthorID: s.user.ID, DocumentVersion: in.DocumentVersion,
		Scope: in.Scope, Content: text, Version: 1, State: open, CreatedAt: now, UpdatedAt: now}
	if a := in.Anchor; a != nil {
		body, err := s.repo.snapshot(ctx, in.DocumentVersion)
		if err != nil {
			return empty, err
		}
		if !matchesAnchor(body, *a) {
			return empty, core.Error(400, "invalid_anchor", "选区与已保存的原文不符，请重新选择 1 至 500 个字符")
		}
		t.AnchorStart, t.AnchorEnd, t.Quote = a.Start, a.End, a.Quote
	}
	if err := s.repo.insert(ctx, t); err != nil {
		return empty, err
	}
	if err := s.audit(ctx, "create", t.ID); err != nil {
		return empty, err
	}
	return threadView{Record: t, AuthorName: s.user.Name}.value(), nil
}

func (s service) audit(ctx context.Context, action, id string) error {
	return core.Audit(ctx, s.repo.tx, s.user.ID, "comment."+action, s.repo.book, id)
}

func (s service) list(ctx context.Context, q listFilter) (page[thread], error) {
	result := page[thread]{Page: q.page, PageSize: q.size, Items: []thread{}}
	if !s.repo.editor && q.scope == internal {
		return result, forbidden()
	}
	rows, total, err := s.repo.threads(ctx, q)
	if err != nil {
		return result, err
	}
	result.Total = total
	for _, row := range rows {
		result.Items = append(result.Items, row.value())
	}
	return result, nil
}

func (s service) detail(ctx context.Context, id string) (thread, error) {
	row, err := s.repo.get(ctx, id)
	if err != nil {
		return thread{}, err
	}
	return row.value(), nil
}

func (s service) replies(ctx context.Context, id string, q listFilter) (page[reply], error) {
	result := page[reply]{Page: q.page, PageSize: q.size, Items: []reply{}}
	current, err := s.repo.get(ctx, id)
	if err != nil {
		return result, err
	}
	rows, err := s.repo.replies(ctx, current.Record.ID, q)
	if err != nil {
		return result, err
	}
	result.Total = int64(current.Record.ReplyCount)
	for _, row := range rows {
		result.Items = append(result.Items, row.value())
	}
	return result, nil
}

// 作者可以处理自己发起的讨论。编辑成员还可处理本篇文档内其他人的讨论。
func (s service) allow(current threadRecord, action string, version int) error {
	if action != addReply && current.AuthorID != s.user.ID && !s.repo.editor {
		return forbidden()
	}
	if version < 1 {
		return invalid("请指定讨论版本")
	}
	if version != current.Version {
		return conflict()
	}
	switch action {
	case addReply, resolve:
		if current.State != open {
			return core.Error(409, "comment_state", "讨论已解决，请先重新打开")
		}
	case reopen:
		if current.State != resolved {
			return core.Error(409, "comment_state", "讨论已经打开")
		}
	default:
		return invalid("不支持此操作")
	}
	return nil
}

func (s service) change(ctx context.Context, id, action string, version int, raw string) (replyResult, error) {
	var result replyResult
	row, err := s.repo.get(ctx, id)
	if err != nil {
		return result, err
	}
	if err := s.allow(row.Record, action, version); err != nil {
		return result, err
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	if action == addReply {
		text, err := content(raw)
		if err != nil {
			return result, err
		}
		item := replyRecord{ID: core.ID(), ThreadID: id, AuthorID: s.user.ID, Content: text, CreatedAt: now}
		if err := s.repo.insertReply(ctx, item); err != nil {
			return result, err
		}
		result.Reply = replyView{Record: item, AuthorName: s.user.Name}.value()
	}
	if err := s.repo.update(ctx, row.Record, action, s.user.ID, now); err != nil {
		return result, err
	}
	if err := s.audit(ctx, action, id); err != nil {
		return result, err
	}
	result.Thread, err = s.detail(ctx, id)
	return result, err
}
