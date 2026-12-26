package team

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"
	"yechuan/internal/core"
)

func validateScope(ctx context.Context, uid string, in bookFields) error {
	if core.SpaceID(ctx, uid) == uid && (in.Visibility != "private" || in.Review) {
		return core.Error(400, "personal_private", "个人文集仅本人可见，发布无需审核")
	}
	return nil
}

func teamRecipient(ctx context.Context, tx *gorm.DB, uid, name string) (string, error) {
	id := core.SpaceID(ctx, uid)
	if id == uid {
		return "", forbidden()
	}
	name = strings.TrimSpace(name)
	if !validName(name, 64) {
		return "", userMissing()
	}
	target, err := activeTeamUser(ctx, tx, id, name)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", core.Error(404, "user_not_found", "未找到该团队的有效成员")
	}
	return target, err
}

// RequireCreate 将平台创建团队权限与每个空间的创建文集权限分开检查。
func RequireCreate(ctx context.Context, tx *gorm.DB, uid string, lock bool) error {
	s, err := currentSpace(ctx, tx, uid, lock)
	if err != nil {
		return err
	}
	if !s.CanCreate {
		return forbidden()
	}
	return nil
}

func RequireExport(ctx context.Context, tx *gorm.DB, uid string) error {
	s, err := currentSpace(ctx, tx, uid, false)
	if err != nil {
		return err
	}
	if !s.AllowExport {
		return core.Error(403, "export_disabled", "当前空间不允许导出")
	}
	return nil
}

// Sharing 用于创建与访客读取，避免分享凭据绕过后来收紧的空间政策。
func Sharing(ctx context.Context, tx *gorm.DB, uid string, members bool) (bool, bool, error) {
	s, err := currentSpace(ctx, tx, uid, false)
	if err != nil {
		return false, false, err
	}
	allowed := s.AllowShare
	if members {
		allowed = !s.Personal
	}
	return allowed, s.AllowExport, nil
}
