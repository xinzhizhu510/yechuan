package share

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"gorm.io/gorm"

	"yechuan/internal/core"
)

func notShared() error {
	return core.Error(404, "share_unavailable", "分享已失效或内容不可用")
}
func guestDenied() error  { return core.Error(403, "share_denied", "当前访问权限不足") }
func limitReached() error { return core.Error(410, "share_limit", "链接已达到访问次数上限") }
func isInlineImage(kind string) bool {
	return kind == "image/png" || kind == "image/jpeg" || kind == "image/gif"
}
func validSecret(s string) bool {
	return len(s) == 64 && core.ValidID(s[:32]) && core.ValidID(s[32:])
}

type visitor func(context.Context, *gorm.DB) (core.User, error)

type guestService struct {
	repo     guestRepository
	identity visitor
}

// 仅在指定成员模式获取团队身份，公开和口令访问匿名记录。账号切换或登录失效
// 不能沿用先前的阅读凭据。已发放的访问会话不会因在目录中切换文档重复扣次。
func (s guestService) authorize(ctx context.Context, link linkRecord, previous string) (string, error) {
	if link.ExpiresAt != nil && !time.Now().Before(*link.ExpiresAt) {
		return "", notShared()
	}
	switch link.Mode {
	case "public", "password":
		return "", nil
	case "members":
		u, err := s.identity(ctx, s.repo.tx)
		if err != nil {
			return "", err
		}
		if previous != "" && u.ID != previous {
			return "", guestDenied()
		}
		ok, err := s.repo.isRecipient(ctx, link, u.ID)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", guestDenied()
		}
		return u.ID, nil
	default:
		return "", notShared()
	}
}

func guestItems(rows []guestRow) ([]guestItem, error) {
	parents := make(map[string]string, len(rows))
	visible := make(map[string]bool, len(rows))
	for _, row := range rows {
		if row.Version == 0 {
			parents[row.ID] = row.ParentID
		} else {
			visible[row.ID] = true
		}
	}
	items := make([]guestItem, 0, len(visible))
	docs := 0
	for _, row := range rows {
		if row.Version == 0 {
			continue
		}
		parent := row.ParentID
		for depth := 0; parent != "" && !visible[parent] && depth <= len(rows); depth++ {
			parent = parents[parent]
		}
		if !visible[parent] || parent == row.ID {
			parent = ""
		}
		if row.Kind == "doc" {
			docs++
		}
		items = append(items, guestItem{ID: row.ID, ParentID: parent, Kind: row.Kind, Title: row.Title, Version: row.Version})
	}
	if docs == 0 {
		return nil, notShared()
	}
	return items, nil
}
func (s guestService) summary(ctx context.Context, link linkRecord, bookName, token string, expires time.Time) (guestTree, error) {
	rows, err := s.repo.tree(ctx, link)
	if err != nil {
		return guestTree{}, err
	}
	items, err := guestItems(rows)
	if err != nil {
		return guestTree{}, err
	}
	// 单篇访问无需返回所属文集的名称。
	if link.NodeID != "" {
		bookName = ""
	}
	return guestTree{AccessToken: token, BookName: bookName, Single: link.NodeID != "", Fixed: link.Fixed, AllowCopy: link.AllowCopy, AllowDownload: link.AllowDownload, AllowExport: link.AllowExport, Items: items, ExpiresAt: expires.UTC()}, nil
}

func (s guestService) open(ctx context.Context, in openRequest) (guestTree, error) {
	var empty guestTree
	if !validSecret(in.Token) {
		return empty, notShared()
	}
	found, err := s.repo.lookupLink(ctx, in.Token)
	if err != nil {
		return empty, err
	}
	if found.Revoked || (found.ExpiresAt != nil && !time.Now().Before(*found.ExpiresAt)) {
		return empty, notShared()
	}
	// 口令在持有文集或链接写锁之前校验。管理端更改条件需要新建链接。
	if found.Mode == "password" {
		if in.Password == "" {
			return empty, core.Error(403, "password_required", "此链接需要访问密码")
		}
		if len(in.Password) > 72 || !verifyPassword(found.PasswordHash, in.Password) {
			return empty, core.Error(403, "password_invalid", "访问密码不正确")
		}
	}
	link, name, err := s.repo.lockLink(ctx, found.ID, true)
	if err != nil {
		return empty, err
	}
	if link.Mode != found.Mode || link.Token != in.Token {
		return empty, notShared()
	}
	uid, err := s.authorize(ctx, link, "")
	if err != nil {
		return empty, err
	}
	if link.MaxVisits > 0 && link.Visits >= link.MaxVisits {
		return empty, limitReached()
	}
	now := time.Now().UTC()
	expires := now.Add(time.Hour)
	if link.ExpiresAt != nil && link.ExpiresAt.Before(expires) {
		expires = *link.ExpiresAt
	}
	var buf [32]byte
	rand.Read(buf[:])
	token := hex.EncodeToString(buf[:])
	summary, err := s.summary(ctx, link, name, token, expires)
	if err != nil {
		return empty, err
	}
	digest := sha256.Sum256([]byte(token))
	err = s.repo.issue(ctx, link, visitRecord{Digest: digest[:], ShareID: link.ID, UserID: uid, CreatedAt: now, ExpiresAt: expires})
	return summary, err
}

func (s guestService) read(ctx context.Context, in readRequest, action string) (any, error) {
	if !validSecret(in.AccessToken) {
		return nil, notShared()
	}
	digest := sha256.Sum256([]byte(in.AccessToken))
	visit, err := s.repo.lookupVisit(ctx, digest[:])
	if err != nil {
		return nil, err
	}
	link, name, err := s.repo.lockLink(ctx, visit.ShareID, false)
	if err != nil {
		return nil, err
	}
	if !time.Now().Before(visit.ExpiresAt) {
		return nil, notShared()
	}
	if _, err = s.authorize(ctx, link, visit.UserID); err != nil {
		return nil, err
	}
	if action == "status" {
		return s.summary(ctx, link, name, in.AccessToken, visit.ExpiresAt)
	}
	if !core.ValidID(in.NodeID) || (link.NodeID != "" && in.NodeID != link.NodeID) {
		return nil, notShared()
	}
	doc, err := s.repo.doc(ctx, link, in.NodeID, action != "asset")
	if err != nil {
		return nil, err
	}
	if in.Version != 0 && in.Version != doc.Version {
		return nil, core.Error(409, "share_changed", "发布版已更新，请刷新后重试")
	}
	switch action {
	case "read":
		return doc, nil
	case "asset":
		if !core.ValidID(in.AssetID) {
			return nil, notShared()
		}
		return s.repo.file(ctx, link, doc, in.AssetID)
	case "export":
		if !link.AllowExport {
			return nil, guestDenied()
		}
		name := strings.Map(func(r rune) rune {
			if r < 32 || r == 127 || r == '/' || r == '\\' {
				return '_'
			}
			return r
		}, doc.Title)
		return core.File{Name: name + ".md", MediaType: "text/markdown; charset=utf-8", Data: []byte(doc.Body)}, nil
	default:
		return nil, notShared()
	}
}
