package connector

import (
	"context"
	"slices"
	"strings"

	"gorm.io/gorm"
	"yechuan/internal/core"
)

// Locations 只能用于账号管理页。对外提供上下文时还须按单个连接的授权范围过滤。
func Locations(ctx context.Context, tx *gorm.DB, u core.User) ([]Location, error) {
	return locationsForGrant(ctx, tx, u, false, nil)
}
func grantLocations(ctx context.Context, tx *gorm.DB, u core.User, c Connection) ([]Location, error) {
	return locationsForGrant(ctx, tx, u, c.locked, &c)
}
func locationsForGrant(ctx context.Context, tx *gorm.DB, u core.User, lock bool, grant *Connection) ([]Location, error) {
	p, err := PlatformPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	spaces, err := grantSpaces(ctx, tx, u.ID)
	if err != nil {
		return nil, err
	}
	roots := []Location{}
	sets := map[bool][]string{}
	allowedBooks := map[string][]string{}
	if grant != nil {
		for _, s := range grant.Scopes {
			allowedBooks[s.SpaceID] = append(allowedBooks[s.SpaceID], s.BookID)
		}
	}
	for _, space := range spaces {
		if grant != nil && len(allowedBooks[space.ID]) == 0 {
			continue
		}
		effective, e := policyForSpace(ctx, tx, p, u.ID, space.ID, lock)
		if e != nil {
			if code, _ := core.PublicProblem(e); code == "connector_forbidden" {
				continue
			}
			return nil, e
		}
		books, e := grantBooks(core.WithSpace(ctx, space.ID), tx, u.ID, allowedBooks[space.ID])
		if e != nil {
			return nil, e
		}
		for _, book := range books {
			if !effective.permits(u.ID, book.ID) {
				continue
			}
			canEdit := book.Role != "reader"
			allowed := grantIntersection(effective.Permissions, grantPermissions, !canEdit || book.Archived)
			if grant != nil {
				allowed = grantIntersection(allowed, grant.Permissions, false)
			}
			if len(allowed) == 0 {
				continue
			}
			roots = append(roots, Location{Target: Target{space.ID, book.ID, ""}, SpaceName: space.Name, BookName: book.Name, Role: book.Role, Archived: book.Archived, Ancestors: []string{}, Permissions: allowed})
			sets[canEdit] = append(sets[canEdit], book.ID)
		}
	}
	byBook := map[string][]grantNode{}
	for editor, ids := range sets {
		rows, e := grantNodes(ctx, tx, ids, editor, grant != nil)
		if e != nil {
			return nil, e
		}
		for _, n := range rows {
			byBook[n.BookID] = append(byBook[n.BookID], n)
		}
	}
	out := []Location{}
	for _, root := range roots {
		if grant != nil {
			out = append(out, externalLocations(root, byBook[root.BookID], grant.Scopes)...)
			continue
		}
		out = append(out, root)
		out = append(out, folderLocations(root, byBook[root.BookID])...)
	}
	return out, nil
}

// 外部助手只收到授权目录以内的路径。用目录 ID 裁剪父链，避免同名目录、
// 名称含分隔符、不可见父文档等情形把上层名称或标识带到客户端。
func externalLocations(root Location, nodes []grantNode, scopes []Target) []Location {
	root.SpaceName, root.BookName = safeLabel(root.SpaceName), safeLabel(root.BookName)
	root.Ancestors = nil
	titles := map[string]string{}
	for _, n := range nodes {
		if n.Kind == "folder" {
			titles[n.ID] = n.Title
		}
	}
	visible := map[string]bool{}
	for _, s := range scopes {
		if s.SpaceID == root.SpaceID && s.BookID == root.BookID {
			visible[s.ParentID] = true
		}
	}
	out := []Location{}
	if visible[""] {
		out = append(out, root)
	}
	for _, l := range folderLocations(root, nodes) {
		path := append(l.Ancestors, l.ParentID)
		if !visible[""] {
			first := slices.IndexFunc(path, func(id string) bool { return visible[id] })
			if first < 0 {
				continue
			}
			path = path[first:]
		}
		parts := make([]string, len(path))
		for i, id := range path {
			parts[i] = safeLabel(titles[id])
		}
		l.Path = strings.Join(parts, " / ")
		l.Ancestors = nil
		out = append(out, l)
	}
	return out
}

func folderLocations(root Location, nodes []grantNode) []Location {
	lookup := make(map[string]grantNode, len(nodes))
	for _, n := range nodes {
		lookup[n.ID] = n
	}
	out := []Location{}
	for _, n := range nodes {
		if n.Kind != "folder" || n.Title == "" {
			continue
		}
		loc := root
		loc.ParentID = n.ID
		titles := []string{n.Title}
		parent := n.Parent
		for depth := 0; parent != "" && depth < len(nodes); depth++ {
			a, ok := lookup[parent]
			if !ok {
				break
			}
			if a.Title != "" {
				titles = append(titles, a.Title)
				if a.Kind == "folder" {
					loc.Ancestors = append(loc.Ancestors, a.ID)
				}
			}
			parent = a.Parent
		}
		if parent != "" {
			continue
		}
		slices.Reverse(loc.Ancestors)
		slices.Reverse(titles)
		loc.Path = strings.Join(titles, " / ")
		out = append(out, loc)
	}
	slices.SortStableFunc(out, func(a, b Location) int { return strings.Compare(a.Path, b.Path) })
	return out
}
