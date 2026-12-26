package library

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"yechuan/internal/core"
)

func (r replacement) validate() error {
	if r.Scope != "body" && r.Scope != "title" && r.Scope != "all" {
		return invalid("请选择标题、正文或全部内容")
	}
	if r.Find == "" || r.Replace == nil || r.Find == *r.Replace {
		return invalid("请输入查找内容及不同的替换内容")
	}
	for _, s := range []string{r.Find, *r.Replace} {
		if strings.ContainsAny(s, "\r\n\x00") || utf8.RuneCountInString(s) > 256 {
			return invalid("查找与替换内容应为单行，各不超过 256 个字符")
		}
	}
	return nil
}

func (in previewRequest) validate() error {
	if err := in.replacement.validate(); err != nil {
		return err
	}
	if in.Page < 1 || in.Page > 2147483647 || in.PageSize < 1 || in.PageSize > 20 {
		return invalid("请提供有效页码，每页 1 至 20 篇")
	}
	if len(in.BookIDs) > 100 {
		return invalid("最多指定 100 本文集，或选择全部可编辑文集")
	}
	seen := make(map[string]bool, len(in.BookIDs))
	for _, id := range in.BookIDs {
		if !core.ValidID(id) || seen[id] {
			return invalid("文集标识无效或重复")
		}
		seen[id] = true
	}
	return nil
}

type replacePlan struct {
	title, body string
	count       int
	changes     []lineChange
}

// 预览与写入共享同一替换算法。查找词不跨行，行号始终对应原 Markdown。
func (r replacement) plan(title, body string) (replacePlan, error) {
	p := replacePlan{title: title, body: body}
	var titles, bodies int
	if r.Scope != "body" {
		titles = strings.Count(title, r.Find)
	}
	if r.Scope != "title" {
		bodies = strings.Count(body, r.Find)
	}
	p.count = titles + bodies
	if p.count == 0 {
		return p, conflict("未找到待替换的内容，请重新预览")
	}
	// 短词替换成长文本可能使 1 MiB 原文膨胀数百倍，先计算字节数再分配。
	next := *r.Replace
	if len(body)+bodies*(len(next)-len(r.Find)) > 1<<20 {
		return p, invalid("替换后正文超过 1 MiB，请缩小范围")
	}
	if titles > 0 {
		p.title = strings.TrimSpace(strings.ReplaceAll(title, r.Find, next))
		if title == p.title {
			return p, invalid("替换后标题没有实际变化，请调整替换内容")
		}
	}
	if bodies > 0 {
		p.body = strings.ReplaceAll(body, r.Find, next)
	}
	if err := validate("doc", p.title, p.body); err != nil {
		return p, err
	}

	// 超限时拒绝整篇，不能签发只展示了部分变化的预览。
	budget := 64 << 10
	if titles > 0 {
		p.changes = append(p.changes, lineChange{Field: "title", Line: 1, Before: title, After: p.title})
		budget -= len(title) + len(p.title)
	}
	if bodies > 0 {
		rest := p.body
		line := 0
		for before := range strings.SplitSeq(body, "\n") {
			line++
			var after string
			after, rest, _ = strings.Cut(rest, "\n")
			if before == after {
				continue
			}
			budget -= len(before) + len(after)
			if len(p.changes) >= 500 || budget < 0 {
				return p, invalid("单篇变更超过 500 行或差异超过 64 KiB，请缩小范围或单篇编辑")
			}
			p.changes = append(p.changes, lineChange{Field: "body", Line: line, Before: before, After: after})
		}
	}
	return p, nil
}

func (key previewKey) preview(ctx context.Context, tx *gorm.DB, uid string, in previewRequest) (previewResult, error) {
	result := previewResult{Items: []previewItem{}, Page: in.Page, PageSize: in.PageSize}
	if err := in.validate(); err != nil {
		return result, err
	}
	rows, total, err := replacementPage(ctx, tx, uid, in)
	if err != nil {
		return result, err
	}
	result.Total = total
	for _, row := range rows {
		if err = ctx.Err(); err != nil {
			return result, err
		}
		item := previewItem{BookID: row.BookID, BookName: row.BookName, NodeID: row.NodeID, Version: row.Version, Title: row.Title, Changes: []lineChange{}}
		p, problem := in.plan(row.Title, row.Body)
		item.Count = p.count
		if problem == nil {
			ids, issue := assetIDs(p.body, row.BookID)
			if issue != nil {
				problem = issue
			} else if len(ids) > 0 {
				repo := repository{book: row.BookID, uid: uid, tx: tx}
				count, err := repo.visibleAssetCount(ctx, ids, true)
				if err != nil {
					return result, err
				}
				if count != len(ids) {
					problem = invalid("替换后图片或附件不可用，请检查地址")
				}
			}
		}
		if problem != nil {
			item.Blocked = problem.Error()
		} else {
			item.Changes = p.changes
			item.Token = key.issue(core.ScopeKey(ctx, uid), applyRequest{replacement: in.replacement, BookID: row.BookID, NodeID: row.NodeID, Version: row.Version}, time.Now())
		}
		result.Items = append(result.Items, item)
	}
	return result, nil
}

// 每次确认只处理一篇文档。文集锁与撤权、归档及编辑共用，失败只回滚本次操作。
func (key previewKey) apply(ctx context.Context, tx *gorm.DB, uid string, in applyRequest) (applyResult, error) {
	var result applyResult
	if err := in.validate(); err != nil {
		return result, err
	}
	if !core.ValidID(in.BookID) || !core.ValidID(in.NodeID) || in.Version <= 0 || !in.Confirmed {
		return result, invalid("请指定文档并逐篇确认替换")
	}
	s, err := newService(ctx, tx, uid, in.BookID, true)
	if err != nil {
		return result, err
	}
	if !s.editor() {
		return result, forbidden()
	}
	n, err := s.lookup(ctx, in.NodeID)
	if err != nil {
		return result, err
	}
	if n.Kind != "doc" || n.Deleted {
		return result, missing()
	}
	m := mutation{Action: "save", Version: in.Version}
	if err = s.authorize(n, m); err != nil {
		return result, err
	}
	if !key.valid(core.ScopeKey(ctx, uid), in, time.Now()) {
		return result, core.Error(409, "replace_preview", "预览失效或替换条件已变化，请重新预览")
	}
	doc, err := s.repo.snapshot(ctx, n)
	if err != nil {
		return result, err
	}
	p, err := in.plan(doc.Title, doc.Body)
	if err != nil {
		return result, err
	}
	m.Title, m.Body = p.title, &p.body
	if err = s.save(ctx, n, m); err != nil {
		return result, err
	}
	return applyResult{Version: n.Version + 1, Count: p.count}, s.repo.audit(ctx, "node.replace", n.ID)
}
