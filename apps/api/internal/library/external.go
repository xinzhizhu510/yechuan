package library

import (
	"context"
	"slices"
	"strings"

	"gorm.io/gorm"

	"yechuan/internal/core"
)

// ExternalBook 的有效期仅限本次事务。文集角色和外部目录授权必须同时成立。
type ExternalBook struct {
	s     service
	root  bool
	items []node
	byID  map[string]node
}

// OpenExternal 中 snapshot 只适用于已开启 REPEATABLE READ 的网页只读请求。
func OpenExternal(ctx context.Context, tx *gorm.DB, uid, book string, roots []string, write, snapshot bool) (*ExternalBook, error) {
	if len(roots) == 0 || !core.ValidID(book) {
		return nil, forbidden()
	}
	if !write && !snapshot {
		// READ COMMITTED 下从读取树到读取正文之间，不能让节点被移出授权范围。
		if err := lockExternalRead(ctx, tx, uid, book); err != nil {
			return nil, err
		}
	}
	s, err := newService(ctx, tx, uid, book, write)
	if err != nil {
		return nil, err
	}
	if write && !s.editor() {
		return nil, forbidden()
	}
	items, err := s.nodes(ctx, "")
	if err != nil {
		return nil, err
	}
	return restrictExternal(s, items, roots)
}

// 只从当前仍存在的授权目录向下遍历。不可用的授权根不能被替换成文集根。
func restrictExternal(s service, items []node, roots []string) (*ExternalBook, error) {
	t := activeTree(items)
	b := &ExternalBook{s: s, root: slices.Contains(roots, ""), byID: map[string]node{}}
	if b.root {
		b.byID = t.byID
	} else {
		var queue []node
		for _, root := range roots {
			if n, ok := t.byID[root]; ok && n.Kind == "folder" {
				queue = append(queue, n)
			}
		}
		for i := 0; i < len(queue); i++ {
			n := queue[i]
			if _, ok := b.byID[n.ID]; ok {
				continue
			}
			b.byID[n.ID] = n
			queue = append(queue, t.children[n.ID]...)
		}
		if len(b.byID) == 0 {
			return nil, missing()
		}
	}
	for _, n := range items {
		if _, ok := b.byID[n.ID]; !ok {
			continue
		}
		if _, ok := b.byID[n.ParentID]; !ok {
			n.ParentID = ""
		}
		b.items = append(b.items, n)
	}
	return b, nil
}

// Tree 仅提供排序所需字段。调用方仍须按连接的读取权限过滤目录与文档。
func (b *ExternalBook) Tree() []node { return b.items }

func (b *ExternalBook) Check(id string) error {
	if _, ok := b.byID[id]; ok || (b.root && id == "") {
		return nil
	}
	return missing()
}

func (b *ExternalBook) Document(ctx context.Context, id string, version int) (document, error) {
	n, ok := b.byID[id]
	if !ok || n.Kind != "doc" {
		return document{}, missing()
	}
	if version != 0 {
		if version < 1 || !b.s.editor() && n.Version != version {
			return document{}, forbidden()
		}
		n.Version = version
	}
	return b.s.repo.snapshot(ctx, n)
}

func (b *ExternalBook) History(ctx context.Context, id string) ([]revision, error) {
	if n, ok := b.byID[id]; !ok || n.Kind != "doc" {
		return nil, missing()
	}
	return b.s.history(ctx, id)
}

// CheckChange 在预览、确认和追加前均校验当前草稿版本及文集审核方式。
func (b *ExternalBook) CheckChange(id string, version int, publish bool) (string, error) {
	n, ok := b.byID[id]
	if !ok || n.Kind != "doc" {
		return "", missing()
	}
	if !b.s.editor() {
		return "", forbidden()
	}
	if err := b.s.authorize(n, mutation{Action: "save", Version: version}); err != nil {
		return "", err
	}
	if !publish {
		return "update", nil
	}
	action := "publish"
	if b.s.review {
		action = "submit"
	}
	_, err := b.s.publication(n, action)
	return action, err
}

func (b *ExternalBook) Publish(ctx context.Context, id string, version int, action string) error {
	if action != "publish" && action != "submit" {
		return forbidden()
	}
	if err := b.Check(id); err != nil {
		return err
	}
	_, err := b.s.change(ctx, id, mutation{Action: action, Version: version})
	return err
}

// CreateDraft 将节点、附件和首版 Markdown 一同写入。附件失败由上层回滚整个事务。
func (b *ExternalBook) CreateDraft(ctx context.Context, parent, kind, title, body string, files []core.File) (string, error) {
	if !b.s.editor() {
		return "", forbidden()
	}
	if err := b.Check(parent); err != nil {
		return "", err
	}
	title = strings.TrimSpace(title)
	if err := validate(kind, title, body); err != nil {
		return "", err
	}
	if kind == "folder" && len(files) > 0 {
		return "", invalid("目录不能包含附件")
	}
	id := core.ID()
	text, ids, err := externalReferences(b.s.repo.book, "", body, len(files))
	if err != nil {
		return "", err
	}
	if err := validate(kind, title, text); err != nil {
		return "", err
	}
	if err := b.s.repo.insertNode(ctx, id, parent, kind, kind == "folder"); err != nil {
		return "", err
	}
	if err := b.attach(ctx, id, ids, files); err != nil {
		return "", err
	}
	if err := b.s.appendVersion(ctx, id, 1, title, text); err != nil {
		return "", err
	}
	return id, b.s.repo.audit(ctx, "node.create", id)
}

func (b *ExternalBook) SaveDraft(ctx context.Context, id string, version int, title, body string, files []core.File, commit bool) (int, error) {
	if _, err := b.CheckChange(id, version, false); err != nil {
		return 0, err
	}
	d, err := b.Document(ctx, id, 0)
	if err != nil {
		return 0, err
	}
	text, ids, err := externalReferences(b.s.repo.book, d.Body, body, len(files))
	if err != nil {
		return 0, err
	}
	if err := validate("doc", strings.TrimSpace(title), text); err != nil {
		return 0, err
	}
	if !commit {
		return version, nil
	}
	if err := b.attach(ctx, id, ids, files); err != nil {
		return 0, err
	}
	result, err := b.s.change(ctx, id, mutation{Action: "save", Version: version, Title: title, Body: &text})
	return result.Version, err
}
