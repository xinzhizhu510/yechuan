package share

import (
	"context"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gorm.io/gorm"

	"yechuan/internal/core"
	"yechuan/internal/team"
)

type management struct {
	tx        *gorm.DB
	uid, book string
}

func invalidLink(message string) error { return core.Error(400, "invalid_share", message) }
func missingLink() error {
	return core.Error(404, "share_not_found", "分享链接不存在或无权访问")
}

func (m management) authorize(ctx context.Context, create bool) error {
	role, _, err := team.Access(ctx, m.tx, m.uid, m.book, create)
	if err != nil {
		return err
	}
	if role != "admin" && role != "owner" {
		return core.Error(403, "share_forbidden", "仅文集所有者和管理员可管理分享")
	}
	return nil
}

func (in *createRequest) validate(now time.Time) error {
	// 限定单篇时不能因漏传字段或传入 null 意外扩大为整本文集。
	if in.NodeID == nil || (*in.NodeID != "" && !core.ValidID(*in.NodeID)) {
		return invalidLink("请明确选择分享文档或整本文集")
	}
	if in.ExpectedPublished != nil && (*in.NodeID == "" || *in.ExpectedPublished < 1) {
		return invalidLink("请检查文档的发布版本")
	}
	if in.MaxVisits < 0 || in.MaxVisits > 2147483647 {
		return invalidLink("访问上限应为 0 到 2147483647 之间的整数")
	}
	if in.ExpiresAt != nil {
		expires := in.ExpiresAt.UTC().Truncate(time.Microsecond)
		if !expires.After(now) || expires.Year() > 9999 {
			return invalidLink("失效时间必须晚于当前时间")
		}
		in.ExpiresAt = &expires
	}
	if in.Mode != "password" && in.Password != "" || in.Mode != "members" && len(in.MemberNames) > 0 {
		return invalidLink("访问方式与密码或成员设置不一致")
	}
	switch in.Mode {
	case "public":
	case "password":
		if !validSharePassword(in.Password) {
			return invalidLink("请输入 6 到 72 字节的非空白访问密码")
		}
	case "members":
		if len(in.MemberNames) < 1 || len(in.MemberNames) > 100 {
			return invalidLink("请选择 1 到 100 位成员")
		}
		seen := make(map[string]bool, len(in.MemberNames))
		for i, value := range in.MemberNames {
			name := strings.TrimSpace(value)
			if name == "" || utf8.RuneCountInString(name) > 64 || strings.IndexFunc(name, unicode.IsControl) >= 0 || seen[name] {
				return invalidLink("成员账号无效或重复")
			}
			in.MemberNames[i], seen[name] = name, true
		}
	default:
		return invalidLink("请选择有效访问方式")
	}
	return nil
}

func (m management) create(ctx context.Context, in createRequest) (createdLink, error) {
	var empty createdLink
	if err := in.validate(time.Now()); err != nil {
		return empty, err
	}
	var hash []byte
	if in.Mode == "password" {
		// 先校验管理权限再计算口令，避免占用文集锁。写入前在锁内再次复核。
		if err := m.authorize(ctx, false); err != nil {
			return empty, err
		}
		var err error
		hash, err = hashPassword(in.Password)
		if err != nil {
			return empty, err
		}
	}
	if err := m.authorize(ctx, true); err != nil {
		return empty, err
	}
	allowed, export, err := team.Sharing(ctx, m.tx, m.uid, in.Mode == "members")
	if err != nil {
		return empty, err
	}
	if !allowed || (in.AllowExport && !export) {
		return empty, core.Error(403, "share_disabled", "当前空间不允许此分享或导出方式")
	}
	if err := m.checkTarget(ctx, *in.NodeID, in.ExpectedPublished); err != nil {
		return empty, err
	}
	members, err := m.recipients(ctx, in.MemberNames)
	if err != nil {
		return empty, err
	}
	now := time.Now().UTC()
	if in.ExpiresAt != nil && !in.ExpiresAt.After(now) {
		return empty, invalidLink("失效时间已过，请重新选择")
	}
	link := linkRecord{
		ID: core.ID(), Token: core.ID() + core.ID(), BookID: m.book, NodeID: *in.NodeID, CreatorID: m.uid,
		Mode: in.Mode, PasswordHash: hash, Fixed: in.Fixed, AllowCopy: in.AllowCopy, AllowDownload: in.AllowDownload, AllowExport: in.AllowExport, ExpiresAt: in.ExpiresAt, MaxVisits: in.MaxVisits, CreatedAt: now,
	}
	if err = m.insert(ctx, link, members); err != nil {
		return empty, err
	}
	if err = core.Audit(ctx, m.tx, m.uid, "share.create", m.book, link.ID); err != nil {
		return empty, err
	}
	return createdLink{ID: link.ID, Token: link.Token}, nil
}

func (m management) revoke(ctx context.Context, id string) (revokedLink, error) {
	var empty revokedLink
	if !core.ValidID(id) {
		return empty, missingLink()
	}
	// 归档不允许新建，但仍要允许撤销旧链接。锁定文集后再复核实际管理权限。
	if err := m.lockForRevoke(ctx); err != nil {
		return empty, err
	}
	if err := m.authorize(ctx, false); err != nil {
		return empty, err
	}
	if err := m.disable(ctx, id); err != nil {
		return empty, err
	}
	if err := core.Audit(ctx, m.tx, m.uid, "share.revoke", m.book, id); err != nil {
		return empty, err
	}
	return revokedLink{ID: id}, nil
}

func (row linkRow) status(now time.Time) string {
	switch {
	case row.Link.Revoked:
		return "revoked"
	case row.Link.ExpiresAt != nil && !now.Before(*row.Link.ExpiresAt):
		return "expired"
	case row.Link.MaxVisits > 0 && row.Link.Visits >= row.Link.MaxVisits:
		return "exhausted"
	case !row.Available:
		return "unavailable"
	default:
		return "active"
	}
}

func (row linkRow) summary(now time.Time, names []string) linkSummary {
	l := row.Link
	status := row.status(now)
	if status != "active" {
		l.Token = ""
	}
	if names == nil {
		names = []string{}
	}
	return linkSummary{
		ID: l.ID, Token: l.Token, NodeID: l.NodeID, Title: row.Title, Mode: l.Mode, MemberNames: names,
		Fixed: l.Fixed, Version: row.Version, AllowCopy: l.AllowCopy, AllowDownload: l.AllowDownload, AllowExport: l.AllowExport,
		ExpiresAt: l.ExpiresAt, MaxVisits: l.MaxVisits, Visits: l.Visits, CreatedAt: l.CreatedAt, Creator: row.Creator, Status: status,
	}
}

func (m management) list(ctx context.Context, q pageQuery) (pageResult[linkSummary], error) {
	out := pageResult[linkSummary]{Page: q.page, PageSize: q.size, Items: []linkSummary{}}
	if err := m.authorize(ctx, false); err != nil {
		return out, err
	}
	rows, total, err := m.links(ctx, q)
	if err != nil {
		return out, err
	}
	names, err := m.memberNames(ctx, rows)
	if err != nil {
		return out, err
	}
	now := time.Now()
	out.Total = total
	for _, row := range rows {
		out.Items = append(out.Items, row.summary(now, names[row.Link.ID]))
	}
	return out, nil
}

func (m management) visits(ctx context.Context, id string, q pageQuery) (pageResult[visitSummary], error) {
	out := pageResult[visitSummary]{Page: q.page, PageSize: q.size, Items: []visitSummary{}}
	if err := m.authorize(ctx, false); err != nil {
		return out, err
	}
	if !core.ValidID(id) {
		return out, missingLink()
	}
	return m.history(ctx, id, q, out)
}
