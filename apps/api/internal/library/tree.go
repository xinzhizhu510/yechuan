package library

import (
	"context"
	"strings"
	"unicode/utf8"
)

type tree struct {
	byID     map[string]node
	children map[string][]node
}

// 输入已按 position、id 排序。独立删除的分支不参与本次移动、复制和删除。
func activeTree(items []node) tree {
	t := tree{byID: make(map[string]node), children: make(map[string][]node)}
	for _, n := range items {
		if n.Deleted {
			continue
		}
		t.byID[n.ID] = n
		t.children[n.ParentID] = append(t.children[n.ParentID], n)
	}
	return t
}

func (t tree) checkParent(id, parent string) error {
	for parent != "" {
		if parent == id {
			return invalid("不能将节点放在自身或其子节点下")
		}
		n, ok := t.byID[parent]
		if !ok {
			return missing()
		}
		parent = n.ParentID
	}
	return nil
}

func (t tree) branch(n node) []node {
	// 父在子前，复制时可以直接找到新的父节点。
	branch := []node{n}
	for i := 0; i < len(branch); i++ {
		branch = append(branch, t.children[branch[i].ID]...)
	}
	return branch
}

func (t tree) neighbor(n node, action string) (node, error) {
	siblings := t.children[n.ParentID]
	for i, item := range siblings {
		if item.ID == n.ID {
			if action == "up" && i > 0 {
				return siblings[i-1], nil
			}
			if action == "down" && i < len(siblings)-1 {
				return siblings[i+1], nil
			}
			break
		}
	}
	return node{}, conflict("已在当前位置的边界")
}

func (s service) reorganize(ctx context.Context, n node, m mutation) (string, error) {
	items, err := s.nodes(ctx, "")
	if err != nil {
		return "", err
	}
	t := activeTree(items)
	switch m.Action {
	case "restore":
		if n.TrashRoot != n.ID {
			return "", conflict("请从回收站恢复这批内容的顶层节点")
		}
		if _, ok := t.byID[n.ParentID]; n.ParentID != "" && !ok {
			return "", conflict("请先恢复上级目录或文档")
		}
		err = s.repo.restore(ctx, n.ID)
	case "delete":
		// 用操作根节点标记这一批，恢复父项不会顺带恢复早前单独删除的子项。
		for _, item := range t.branch(n) {
			err = s.repo.trash(ctx, n.ID, item.ID)
			if err != nil {
				return "", err
			}
		}
	case "move", "copy":
		if m.ParentID == nil {
			return "", invalid("请选择目标位置")
		}
		if err := t.checkParent(n.ID, *m.ParentID); err != nil {
			return "", err
		}
		if m.Action == "copy" {
			return s.copyBranch(ctx, t.branch(n), *m.ParentID)
		}
		err = s.repo.move(ctx, n.ID, *m.ParentID)
	case "up", "down":
		other, e := t.neighbor(n, m.Action)
		if e != nil {
			return "", e
		}
		err = s.repo.swap(ctx, n, other)
	default:
		return "", invalid("不支持该目录操作")
	}
	return n.ID, err
}

func (s service) copyBranch(ctx context.Context, branch []node, parent string) (string, error) {
	ids := make(map[string]string, len(branch))
	for i, n := range branch {
		d, err := s.repo.snapshot(ctx, n)
		if err != nil {
			return "", err
		}
		in := newNode{ParentID: ids[n.ParentID], Kind: n.Kind, Title: d.Title, Body: d.Body}
		if i == 0 {
			in.ParentID = parent
			in.Title = copyTitle(d.Title)
		}
		// 只复制当前内容为独立草稿，不继承审核、发布、收藏状态或历史。
		ids[n.ID], err = s.insert(ctx, in)
		if err != nil {
			return "", err
		}
	}
	return ids[branch[0].ID], nil
}

func copyTitle(title string) string {
	const suffix = "（副本）"
	r := []rune(title)
	return strings.TrimSpace(string(r[:min(len(r), 255-utf8.RuneCountInString(suffix))])) + suffix
}
