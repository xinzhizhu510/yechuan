package search

import (
	"cmp"
	"context"
	"slices"
	"strings"
)

func search(ctx context.Context, repo repository, q query) (response, error) {
	books, err := repo.books(ctx, q)
	if err != nil {
		return response{}, err
	}
	var results []hit
	if q.source == "all" && (q.kind == "all" || q.kind == "book") {
		for _, b := range books {
			var body evidence
			if q.scope == "all" || q.scope == "body" {
				body = q.inspect(b.Description, false)
			}
			if m, ok := q.matchVersion(b.Name, "", body); ok {
				m.Source, m.Version = "book", b.Version
				results = append(results, hit{BookID: b.ID, BookName: b.Name, Kind: "book", Title: b.Name, Path: []string{}, Matches: []match{m}})
			}
		}
	}
	if len(books) == 0 || q.kind == "book" {
		return paginate(results, q), nil
	}

	nodes, err := repo.nodes(ctx, q)
	if err != nil {
		return response{}, err
	}
	var bodies map[versionKey]evidence
	if len(nodes) > 0 && q.kind != "folder" && (q.scope == "all" || q.scope == "body") {
		bodies, err = repo.bodies(ctx, q)
		if err != nil {
			return response{}, err
		}
	}
	names := make(map[string]string, len(books))
	for _, b := range books {
		names[b.ID] = b.Name
	}
	tree := make(nodeTree, len(nodes))
	for i := range nodes {
		tree[nodes[i].ID] = &nodes[i]
	}
	for _, n := range nodes {
		if err := ctx.Err(); err != nil {
			return response{}, err
		}
		if q.kind != "all" && q.kind != n.Kind {
			continue
		}
		if item, ok := tree.lookup(q, n, names[n.BookID], bodies); ok {
			results = append(results, item)
		}
	}
	return paginate(results, q), nil
}

type nodeTree map[string]*node

// 使用命中来源对应的祖先标题，读者越过未发布父文档，与工作区目录一致。
func (tree nodeTree) ancestors(n node, draft bool) []string {
	path := []string{}
	parent := tree[n.ParentID]
	// 写入会拒绝循环。遇到损坏的旧记录时也不能越过文集边界或无限循环。
	for depth := 0; parent != nil && parent.BookID == n.BookID && depth < len(tree); depth++ {
		title := parent.PublishedTitle
		if draft && parent.Draft > 0 {
			title = parent.DraftTitle
		}
		if title != "" {
			path = append(path, title)
		}
		parent = tree[parent.ParentID]
	}
	slices.Reverse(path)
	return path
}

func (tree nodeTree) lookup(q query, n node, bookName string, bodies map[versionKey]evidence) (hit, bool) {
	item := hit{BookID: n.BookID, BookName: bookName, NodeID: n.ID, Kind: n.Kind}
	consider := func(source, title string, version int) {
		if version == 0 || q.source != "all" && q.source != source {
			return
		}
		var path []string
		var full string
		if q.scope == "path" || q.scope == "quick" || q.scope == "all" {
			path = tree.ancestors(n, source == "draft")
			full = bookName
			if len(path) > 0 {
				full += "/" + strings.Join(path, "/")
			}
		}
		m, ok := q.matchVersion(title, full, bodies[versionKey{n.ID, version}])
		if !ok {
			return
		}
		m.Source, m.Version = source, version
		if len(item.Matches) == 0 {
			if path == nil {
				path = tree.ancestors(n, source == "draft")
			}
			item.Title, item.Path = title, path
		}
		item.Matches = append(item.Matches, m)
	}
	// 仅读取实际命中的标题与路径，避免用最新草稿覆盖仅发布版命中的摘要。
	consider("draft", n.DraftTitle, n.Draft)
	consider("published", n.PublishedTitle, n.Published)
	return item, len(item.Matches) > 0
}

func rank(h hit) int {
	best := 12
	for _, m := range h.Matches {
		score := modeRank(m.Mode) * 3
		switch m.Field {
		case "title":
			best = min(best, score)
		case "body":
			best = min(best, score+1)
		default:
			best = min(best, score+2)
		}
	}
	return best
}

func paginate(results []hit, q query) response {
	out := response{Items: []hit{}, Total: len(results), Page: q.page, PageSize: q.size}
	start := int64(q.page-1) * int64(q.size)
	if start >= int64(out.Total) {
		return out
	}
	// 先按文档合并、再排序分页，不能在一页中重复统计发布版和草稿。
	slices.SortFunc(results, func(a, b hit) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), strings.Compare(a.BookName, b.BookName),
			strings.Compare(a.Title, b.Title), strings.Compare(a.BookID, b.BookID), strings.Compare(a.NodeID, b.NodeID))
	})
	out.Items = results[int(start):min(int(start)+q.size, out.Total)]
	return out
}
