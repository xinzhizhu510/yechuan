package transfer

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"yechuan/internal/core"
	"yechuan/internal/library"
	"yechuan/internal/team"
)

type previewKey [32]byte
type upload struct {
	filename, token, name string
	content               []byte
}

func digest(data []byte) string {
	d := sha256.Sum256(data)
	return hex.EncodeToString(d[:])
}

// 服务端不缓存预览文件。凭据绑定账号、原始文件名、全部字节和随机文集标识。
// 最终写入用同一标识作唯一键，换操作号重新提交同一预览也无法生成第二本。
func (key previewKey) sign(uid, filename, hash, book string, now time.Time) string {
	head := strconv.FormatInt(now.Unix(), 10) + "." + book
	mac := hmac.New(sha256.New, key[:])
	fmt.Fprintf(mac, "%s\x00%s\x00%s\x00%s", head, uid, filename, hash)
	return head + "." + hex.EncodeToString(mac.Sum(nil))
}
func (key previewKey) verify(uid, filename, hash, token string, now time.Time) (string, error) {
	stamp, tail, _ := strings.Cut(token, ".")
	book, _, ok := strings.Cut(tail, ".")
	at, err := strconv.ParseInt(stamp, 10, 64)
	if !ok || err != nil || !core.ValidID(book) || at > now.Unix() || at <= now.Add(-15*time.Minute).Unix() ||
		!hmac.Equal([]byte(token), []byte(key.sign(uid, filename, hash, book, time.Unix(at, 0)))) {
		return "", core.Error(409, "import_preview_expired", "文件已变化或预览已过期，请重新预览")
	}
	return book, nil
}
func (key previewKey) prepare(ctx context.Context, r importRepository, in upload, confirm bool) (*plan, error) {
	hash := digest(in.content)
	book := core.ID()
	if confirm {
		var err error
		book, err = key.verify(core.ScopeKey(ctx, r.uid), in.filename, hash, in.token, time.Now())
		if err != nil {
			return nil, err
		}
	}
	data, err := parseArchive(ctx, in.filename, in.content)
	if err != nil {
		return nil, err
	}
	p, err := buildPlan(ctx, data, in.filename, hash, book)
	if err != nil {
		return nil, err
	}
	if p.report.Issues == nil {
		p.report.Issues = []issue{}
	}
	if !confirm {
		names, err := r.names(ctx)
		if err != nil {
			return nil, err
		}
		if names[strings.ToLower(p.report.Name)] {
			p.warn("book_name_conflict", in.filename, "已存在同名文集，系统已建议新名称，不会覆盖原文集")
			for n := 2; ; n++ {
				suffix := fmt.Sprintf("（%d）", n)
				proposed := truncate(p.report.Name, 120-utf8.RuneCountInString(suffix)) + suffix
				if !names[strings.ToLower(proposed)] {
					p.report.Name = proposed
					break
				}
			}
		}
	}
	return p, nil
}
func (key previewKey) preview(p *plan, uid string) previewResponse {
	token := key.sign(uid, p.report.Filename, p.report.Digest, p.report.BookID, time.Now())
	p.report.BookID = ""
	for i := range p.report.Items {
		p.report.Items[i].ID = ""
	}
	return previewResponse{Token: token, Report: p.report}
}
func (key previewKey) confirm(ctx context.Context, tx *gorm.DB, user core.User, in upload, p *plan) (report, error) {
	var empty report
	if err := team.RequireCreate(ctx, tx, user.ID, true); err != nil {
		return empty, err
	}
	book, err := key.verify(core.ScopeKey(ctx, user.ID), in.filename, p.report.Digest, in.token, time.Now())
	if err != nil {
		return empty, err
	}
	r := importRepository{tx, user.ID}
	used, err := r.used(ctx, book)
	if err != nil {
		return empty, err
	}
	if used {
		return empty, core.Error(409, "duplicate", "该预览已导入，请刷新工作台确认结果")
	}
	names, err := r.names(ctx)
	if err != nil {
		return empty, err
	}
	name := strings.TrimSpace(in.name)
	if names[strings.ToLower(name)] {
		return empty, core.Error(409, "import_name_conflict", "已有同名文集，请更换名称后重试")
	}
	if !utf8.ValidString(name) || strings.IndexFunc(name, unsafeRune) >= 0 {
		return empty, invalidArchive("请检查文集名称")
	}
	if _, err = team.CreateImported(ctx, tx, user, book, name, p.report.Description); err != nil {
		return empty, err
	}
	if err = library.ImportDrafts(ctx, tx, user, book, p.nodes, p.assets); err != nil {
		return empty, err
	}
	if p.report.Name != name {
		p.warn("book_renamed", in.filename, "原文集名为「"+p.report.Name+"」，本次导入为「"+name+"」")
	}
	p.report.Name = name
	p.report.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	if err = r.save(ctx, p.report, in.content); err != nil {
		return empty, err
	}
	if err = core.Audit(ctx, tx, user.ID, "book.import", book, ""); err != nil {
		return empty, err
	}
	return p.report, team.CheckQuota(ctx, tx, user.ID)
}

func (r importRepository) history(ctx context.Context, id string, download bool) (any, error) {
	role, _, err := team.Access(ctx, r.db, r.uid, id, false)
	if err != nil {
		return nil, err
	}
	if role != "owner" {
		return nil, core.Error(403, "import_history_forbidden", "仅原导入人仍为所有者时可访问导入记录")
	}
	summary, err := r.report(ctx, id)
	if err != nil {
		return nil, err
	}
	if !download {
		return historyResponse{Report: summary}, nil
	}
	if summary == nil {
		return nil, core.Error(404, "import_not_found", "没有可下载的原文件")
	}
	if err := team.RequireExport(ctx, r.db, r.uid); err != nil {
		return nil, err
	}
	data, err := r.source(ctx, id)
	if err != nil {
		return nil, err
	}
	if digest(data) != summary.Digest {
		return nil, core.Error(409, "import_source_changed", "原文件校验失败，请联系管理员核对备份")
	}
	return core.File{Name: summary.Filename, Data: data}, nil
}
