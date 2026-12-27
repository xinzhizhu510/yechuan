package connector

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"

	"yechuan/internal/core"
	"yechuan/internal/library"
)

func documentRoots(c Connection, in Request) []string {
	var roots []string
	for _, v := range c.Scopes {
		if v.SpaceID == in.SpaceID && v.BookID == in.BookID {
			roots = append(roots, v.ParentID)
		}
	}
	return roots
}

func documentAccess(c Connection, tool string, files int) bool {
	if len(c.Permissions) == 0 || files > 0 && (!slices.Contains(c.Permissions, "upload") || tool != "save_record" && tool != "append_document") {
		return false
	}
	var need string
	switch tool {
	case "list_tree", "check_target":
		return true
	case "search", "find_similar":
		need = "search"
	case "get_document", "get_history":
		need = "read"
	case "save_record":
		need = "create"
	case "append_document":
		need = "append"
	case "create_folder":
		need = "folder"
	case "prepare_update":
		need = "update"
	case "prepare_publish":
		return slices.Contains(c.Permissions, "submit") || slices.Contains(c.Permissions, "publish")
	default:
		return false
	}
	return slices.Contains(c.Permissions, need)
}

// RunDocument 只在身份、连接和团队策略复核后的现有事务中执行。外部协议
// 无法传入 commit；只有网页确认服务能执行已绑定到具体版本的修改或发布。
func RunDocument(ctx context.Context, tx *gorm.DB, u core.User, c Connection, tool string, in Request, assets []Asset, commit bool) (Result, error) {
	if !core.ValidID(in.SpaceID) || !core.ValidID(in.BookID) || in.SpaceID != core.SpaceID(ctx, u.ID) || !documentAccess(c, tool, len(assets)) {
		return Result{}, grantDenied()
	}
	if len(assets) != len(in.AssetIDs) {
		return Result{}, grantInvalid("请检查暂存附件列表")
	}
	write := tool == "save_record" || tool == "append_document" || tool == "create_folder" || tool == "prepare_update" || tool == "prepare_publish"
	b, err := library.OpenExternal(ctx, tx, u.ID, in.BookID, documentRoots(c, in), write, tool == "check_target" && !commit)
	if err != nil {
		return Result{}, err
	}

	read := slices.Contains(c.Permissions, "read")
	searchable := slices.Contains(c.Permissions, "search")
	switch tool {
	case "check_target":
		if in.NodeID != "" {
			for _, n := range b.Tree() {
				if n.ID == in.NodeID {
					return Result{NodeID: n.ID, Version: n.Version, Published: n.Published, Pending: n.Pending, Data: n.ParentID}, nil
				}
			}
			return Result{}, b.Check(in.NodeID)
		}
		return Result{}, b.Check(in.ParentID)
	case "list_tree":
		return treeResult(b, read || searchable), nil
	case "get_document":
		return readDocument(ctx, b, in.NodeID, in.Version)
	case "get_history":
		items, err := b.History(ctx, in.NodeID)
		if err != nil {
			return Result{}, err
		}
		for i := range items {
			items[i].Title = safeLabel(items[i].Title)
		}
		return Result{State: "ok", NodeID: in.NodeID, Data: items}, nil
	case "search", "find_similar":
		items, err := searchDocuments(ctx, b, in, read, tool == "find_similar")
		if err != nil {
			return Result{}, err
		}
		return Result{State: "ok", Data: items}, nil
	case "prepare_publish":
		return publishDocument(ctx, b, c, in, commit)
	}
	files := make([]core.File, len(assets))
	redactions := 0
	for i, a := range assets {
		f, n, err := checkedFile(a)
		if err != nil {
			return Result{}, err
		}
		files[i] = f
		redactions += n
	}
	if tool == "save_record" || tool == "create_folder" {
		return createDocument(ctx, b, in, files, redactions, tool == "create_folder", searchable, read)
	}
	return editDocument(ctx, b, in, files, redactions, tool == "append_document", commit)
}

type externalNode struct {
	ID        string `json:"id"`
	ParentID  string `json:"parentId"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Version   int    `json:"version"`
	Published int    `json:"published"`
}

func treeResult(b *library.ExternalBook, includeDocs bool) Result {
	items := make([]externalNode, 0, len(b.Tree()))
	folders := map[string]bool{}
	if !includeDocs {
		for _, n := range b.Tree() {
			if n.Kind == "folder" {
				folders[n.ID] = true
			}
		}
	}
	for _, n := range b.Tree() {
		if !includeDocs && n.Kind != "folder" {
			continue
		}
		parent := n.ParentID
		// 只写连接可在目录间导航，但不能反推出未授权的父文档 ID。
		if !includeDocs && !folders[parent] {
			parent = ""
		}
		items = append(items, externalNode{n.ID, parent, n.Kind, safeLabel(n.Title), n.Version, n.Published})
	}
	return Result{State: "ok", Data: items}
}

func readDocument(ctx context.Context, b *library.ExternalBook, id string, version int) (Result, error) {
	d, err := b.Document(ctx, id, version)
	if err != nil {
		return Result{}, err
	}
	t, n, err := sanitizeText(d.Title)
	if err != nil {
		return Result{}, err
	}
	body, m, err := sanitizeText(d.Body)
	if err != nil {
		return Result{}, err
	}
	return Result{State: "ok", NodeID: d.ID, Title: t, Body: body, Version: d.Version, Published: d.Published, Pending: d.Pending, Redactions: n + m}, nil
}

func createDocument(ctx context.Context, b *library.ExternalBook, in Request, files []core.File, redactions int, folder, searchable, read bool) (Result, error) {
	if err := b.Check(in.ParentID); err != nil {
		return Result{}, err
	}
	kind := "doc"
	if folder {
		kind = "folder"
	}
	if in.NodeID != "" || in.Version != 0 || strings.TrimSpace(in.Title) == "" || utf8.RuneCountInString(in.Title) > 255 || (!folder && strings.TrimSpace(in.Body) == "") || (folder && in.Body != "") {
		return Result{}, grantInvalid("请核对新建目标、标题和正文，目录无需正文")
	}
	t, n, err := sanitizeText(strings.TrimSpace(in.Title))
	if err != nil {
		return Result{}, err
	}
	body, m, err := sanitizeText(in.Body)
	if err != nil {
		return Result{}, err
	}
	if !folder && searchable && in.Duplicate != "new" {
		matches, err := searchDocuments(ctx, b, Request{Title: t, Body: body}, read, true)
		if err != nil {
			return Result{}, err
		}
		if len(matches) > 0 {
			return Result{State: "needs_choice", Data: matches, Redactions: n + m + redactions}, nil
		}
	}
	id, err := b.CreateDraft(ctx, in.ParentID, kind, t, body, files)
	if err != nil {
		return Result{}, err
	}
	r := Result{State: "saved", NodeID: id, Title: t, Version: 1, Redactions: n + m + redactions}
	if folder {
		r.Published = 1
	}
	return r, nil
}

func editDocument(ctx context.Context, b *library.ExternalBook, in Request, files []core.File, redactions int, appendOnly, commit bool) (Result, error) {
	if _, err := b.CheckChange(in.NodeID, in.Version, false); err != nil {
		return Result{}, err
	}
	if strings.TrimSpace(in.Body) == "" {
		return Result{}, grantInvalid("请输入要保存的正文")
	}
	d, err := b.Document(ctx, in.NodeID, 0)
	if err != nil {
		return Result{}, err
	}
	body, m, err := sanitizeText(in.Body)
	if err != nil {
		return Result{}, err
	}
	if appendOnly {
		if in.Title != "" && in.Title != d.Title {
			return Result{}, grantInvalid("追加操作不能修改标题")
		}
		// 只写授权不能借追加取回原稿，也不能用替换的方式破坏已有内容。
		version, err := b.SaveDraft(ctx, d.ID, d.Version, d.Title, d.Body+"\n\n"+body, files, true)
		if err != nil {
			return Result{}, err
		}
		return Result{State: "saved", NodeID: d.ID, Version: version, Published: d.Published, Pending: d.Pending, Redactions: redactions + m}, nil
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = d.Title
	}
	title, n, err := sanitizeText(title)
	if err != nil {
		return Result{}, err
	}
	version, err := b.SaveDraft(ctx, d.ID, d.Version, title, body, nil, commit)
	if err != nil {
		return Result{}, err
	}
	result := Result{State: "saved", Action: "update", NodeID: d.ID, Version: version, Published: d.Published, Pending: d.Pending, Redactions: n + m}
	if !commit {
		before, err := readDocument(ctx, b, d.ID, 0)
		if err != nil {
			return Result{}, err
		}
		result.State = "needs_confirmation"
		result.Data = d.ParentID
		result.BeforeTitle, result.BeforeBody = before.Title, before.Body
		result.Title, result.Body = title, body
	}
	return result, nil
}

func publishDocument(ctx context.Context, b *library.ExternalBook, c Connection, in Request, commit bool) (Result, error) {
	action, err := b.CheckChange(in.NodeID, in.Version, true)
	if err != nil {
		return Result{}, err
	}
	if !slices.Contains(c.Permissions, action) {
		return Result{}, grantDenied()
	}
	d, err := readDocument(ctx, b, in.NodeID, 0)
	if err != nil {
		return Result{}, err
	}
	// 发布的是不可变快照，不能仅把对照页脱敏后发布仍含凭据的原文。
	if d.Redactions != 0 {
		return Result{}, core.Error(422, "sensitive_content", "草稿含敏感信息，请先保存脱敏后的版本")
	}
	d.Action = action
	if !commit {
		if d.Published > 0 {
			old, err := readDocument(ctx, b, d.NodeID, d.Published)
			if err != nil {
				return Result{}, err
			}
			d.BeforeTitle, d.BeforeBody = old.Title, old.Body
		}
		for _, n := range b.Tree() {
			if n.ID == d.NodeID {
				d.Data = n.ParentID
				break
			}
		}
		d.State = "needs_confirmation"
		return d, nil
	}
	if err := b.Publish(ctx, d.NodeID, d.Version, action); err != nil {
		return Result{}, err
	}
	d.Body, d.Title = "", ""
	if action == "publish" {
		d.State = "published"
		d.Published = d.Version
	} else {
		d.State = "submitted"
		d.Pending = d.Version
	}
	return d, nil
}
