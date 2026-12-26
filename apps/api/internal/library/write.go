package library

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	"gorm.io/gorm"

	"yechuan/internal/core"
	"yechuan/internal/demo"
)

func validate(kind, title, body string) error {
	if kind != "folder" && kind != "doc" {
		return invalid("请选择目录或文档")
	}
	if kind == "folder" && body != "" {
		return invalid("目录不支持正文")
	}
	if title == "" || utf8.RuneCountInString(title) > 255 || strings.IndexFunc(title, unicode.IsControl) >= 0 {
		return invalid("标题应为 1 至 255 个字符且不能换行")
	}
	if len(body) > 1<<20 {
		return invalid("正文大小不能超过 1 MiB")
	}
	return nil
}

func (s service) create(ctx context.Context, in newNode) (nodeResult, error) {
	if !s.editor() {
		return nodeResult{}, forbidden()
	}
	if in.ParentID != "" {
		if !core.ValidID(in.ParentID) {
			return nodeResult{}, invalid("上级标识无效")
		}
		parent, err := s.lookup(ctx, in.ParentID)
		if err != nil {
			return nodeResult{}, err
		}
		if parent.Deleted {
			return nodeResult{}, missing()
		}
	}
	id, err := s.insert(ctx, in)
	if err != nil {
		return nodeResult{}, err
	}
	return nodeResult{ID: id}, s.repo.audit(ctx, "node.create", id)
}

func (s service) insert(ctx context.Context, in newNode) (string, error) {
	title := strings.TrimSpace(in.Title)
	if err := validate(in.Kind, title, in.Body); err != nil {
		return "", err
	}
	id := core.ID()
	if err := s.repo.insertNode(ctx, id, in.ParentID, in.Kind, in.Kind == "folder"); err != nil {
		return "", err
	}
	return id, s.appendVersion(ctx, id, 1, title, in.Body)
}

func (s service) appendVersion(ctx context.Context, id string, version int, title, body string) error {
	if err := s.repo.insertVersion(ctx, id, version, title, body); err != nil {
		return err
	}
	return s.linkAssets(ctx, id, version, body)
}

// Seed 仅由创建新文集的调用者在同一事务中执行，示例与公开演示表相互独立。
func Seed(ctx context.Context, tx *gorm.DB, u core.User, bookID string, docs []demo.Document) error {
	s := service{repo: repository{tx: tx, book: bookID, uid: u.ID}, role: "owner"}
	folders := make(map[string]string)
	for _, d := range docs {
		parent := folders[d.Section]
		if parent == "" {
			id, err := s.insert(ctx, newNode{Kind: "folder", Title: d.Section})
			if err != nil {
				return err
			}
			parent = id
			folders[d.Section] = parent
		}
		if _, err := s.insert(ctx, newNode{ParentID: parent, Kind: "doc", Title: d.Title, Body: d.Body}); err != nil {
			return err
		}
	}
	return s.repo.audit(ctx, "node.seed", "")
}

// ApplyAssistantDraft 复用普通保存的版本、附件关联、审核快照和审计规则。
func ApplyAssistantDraft(ctx context.Context, tx *gorm.DB, uid, bookID, nodeID string, version int, title, body string) (int, error) {
	s, err := newService(ctx, tx, uid, bookID, true)
	if err != nil {
		return 0, err
	}
	result, err := s.change(ctx, nodeID, mutation{Action: "save", Version: version, Title: title, Body: &body})
	return result.Version, err
}

func (s service) change(ctx context.Context, nodeID string, m mutation) (nodeResult, error) {
	if m.Action != "star" && !s.editor() {
		return nodeResult{}, forbidden()
	}
	n, err := s.lookup(ctx, nodeID)
	if err != nil {
		return nodeResult{}, err
	}
	if err := s.authorize(n, m); err != nil {
		return nodeResult{}, err
	}

	id := n.ID
	switch m.Action {
	case "star":
		if m.Starred == nil {
			return nodeResult{}, invalid("请指定收藏状态")
		}
		if *m.Starred != n.Starred {
			err = s.repo.setStar(ctx, id, *m.Starred)
		}
	case "save", "revert":
		err = s.save(ctx, n, m)
	case "submit", "publish", "approve", "reject", "withdraw":
		err = s.publish(ctx, n, m)
	case "move", "copy", "up", "down", "delete", "restore":
		id, err = s.reorganize(ctx, n, m)
	default:
		return nodeResult{}, invalid("不支持该文档操作")
	}
	if err != nil {
		return nodeResult{}, err
	}
	if m.Action != "star" {
		if err = s.repo.audit(ctx, "node."+m.Action, id); err != nil {
			return nodeResult{}, err
		}
	}
	if m.Action == "save" || m.Action == "revert" {
		return nodeResult{ID: id, Version: n.Version + 1}, nil
	}
	return nodeResult{ID: id}, nil
}

func (s service) authorize(n node, m mutation) error {
	switch m.Action {
	case "delete", "restore", "approve", "reject", "withdraw":
		if !s.manager() {
			return forbidden()
		}
	case "star":
	default:
		if !s.editor() {
			return forbidden()
		}
	}
	if n.Deleted != (m.Action == "restore") {
		return conflict("节点已变更，请刷新目录后重试")
	}
	if m.Version <= 0 {
		return invalid("请提供当前版本")
	}
	// 审核者操作的是已提交的不可变快照，期间更新草稿不应阻碍审核。
	if m.Action == "approve" || m.Action == "reject" {
		if n.Pending == 0 || n.Pending != m.Target {
			return conflict("待审核版本已变更，请重新打开审核内容")
		}
	} else if n.Version != m.Version {
		return core.Error(409, "version_conflict", "文档已有新版本，请对比最新内容后再操作")
	}
	return nil
}

func (s service) save(ctx context.Context, n node, m mutation) error {
	title := strings.TrimSpace(m.Title)
	var body string
	if m.Action == "revert" {
		if m.Target < 1 || m.Target >= n.Version {
			return invalid("请选择之前的版本")
		}
		previous := n
		previous.Version = m.Target
		d, err := s.repo.snapshot(ctx, previous)
		if err != nil {
			return err
		}
		title, body = d.Title, d.Body
	} else if m.Body != nil {
		body = *m.Body
	} else if n.Kind == "doc" {
		return invalid("缺少正文，请保留原文后再提交")
	}

	if err := validate(n.Kind, title, body); err != nil {
		return err
	}
	next := n.Version + 1
	if err := s.appendVersion(ctx, n.ID, next, title, body); err != nil {
		return err
	}
	// 目录没有可发布的正文，名称变动即时生效。文档保存不移动发布或待审指针。
	if n.Kind == "folder" {
		n.Published = next
	}
	return s.repo.advanceVersion(ctx, n, next)
}

func (s service) publication(n node, action string) (node, error) {
	if n.Kind != "doc" {
		return n, invalid("只有文档可以发布")
	}
	switch action {
	case "publish", "submit":
		if (action == "submit") != s.review {
			return n, conflict("发布审核设置已改变，请刷新文集")
		}
		if n.Pending != 0 {
			return n, conflict("已有版本待审核，请先完成该次审核")
		}
		if n.Version == n.Published {
			return n, conflict("当前版本已经发布")
		}
		if s.review {
			n.Pending = n.Version
		} else {
			n.Published = n.Version
			n.Withdrawn = false
		}
	case "approve":
		n.Published, n.Pending = n.Pending, 0
		n.Withdrawn = false
	case "reject":
		n.Pending = 0
	case "withdraw":
		if n.Published == 0 {
			return n, conflict("该文档尚未发布")
		}
		n.Published, n.Pending = 0, 0
		n.Withdrawn = true
	default:
		return n, invalid("不支持该发布操作")
	}
	return n, nil
}

func (s service) publish(ctx context.Context, n node, m mutation) error {
	next, err := s.publication(n, m.Action)
	if err != nil {
		return err
	}
	return s.repo.setPublication(ctx, next)
}
