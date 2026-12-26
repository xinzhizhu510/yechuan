package team

import (
	"context"
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"errors"
	"strings"

	"gorm.io/gorm"

	"yechuan/internal/core"
)

type deviceKey struct{}

type registrationRequest struct {
	loginRequest
	Nickname   string `json:"nickname"`
	InviteCode string `json:"inviteCode"`
}

type recoveryRequest struct {
	loginRequest
	RecoveryCode string `json:"recoveryCode"`
}

type profileRequest struct {
	Nickname string `json:"nickname"`
	Avatar   string `json:"avatar"`
}

type passwordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	Password        string `json:"password"`
}

type managedAccountRequest struct {
	Action string `json:"action"`
	passwordRequest
}

type accountPolicyResponse struct {
	accountPolicy
	ExternalShares int64 `json:"externalShares"`
}

func validRegistration(mode string) bool {
	return mode == "open" || mode == "invite" || mode == "closed"
}
func invalidPolicy() error {
	return core.Error(400, "invalid_policy", "请选择有效的平台策略")
}

func (s sessionService) register(ctx context.Context, req registrationRequest, previous []byte) (issuedSession, string, error) {
	var issued issuedSession
	var code string
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		setup, err := needsSetup(ctx, tx)
		if err != nil {
			return err
		}
		if setup {
			return core.Error(403, "setup_required", "请先由管理员完成初始化")
		}
		p, err := lockingPlatformPolicy(ctx, tx)
		if err != nil {
			return err
		}
		if p.Registration == "closed" {
			return core.Error(403, "registration_closed", "请联系平台管理员开通账号")
		}
		req.InviteCode = strings.TrimSpace(req.InviteCode)
		// 开放注册时从邀请入口进入也核对邀请资格，防止用户误认已加入失效团队。
		if p.Registration == "invite" || req.InviteCode != "" {
			valid, err := spaceInviteValid(ctx, tx, req.InviteCode)
			if err != nil {
				return err
			}
			if !valid {
				return core.Error(403, "invite_required", "请提供有效的团队邀请码")
			}
		}
		// 个人空间以账号 ID 标识，注册不写入团队成员表，也不授予平台管理权。
		u, err := insertUser(ctx, tx, req.Name, req.Password, req.Nickname, false, p.DefaultCanCreate, false)
		if err != nil {
			return err
		}
		code, err = newRecoveryCode(ctx, tx, u.ID)
		if err != nil {
			return err
		}
		if err = core.Audit(ctx, tx, u.ID, "user.register", "", u.ID); err != nil {
			return err
		}
		issued, err = issue(ctx, tx, u, previous)
		return err
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return issuedSession{}, "", err
	}
	return issued, code, nil
}

func newRecoveryCode(ctx context.Context, tx *gorm.DB, uid string) (string, error) {
	// 恢复码具有独立的随机值，明文仅在成功创建的响应中出现一次。
	code := core.ID()
	digest := sha256.Sum256([]byte(code))
	return code, updateAccount(ctx, tx, uid, map[string]any{"recovery_hash": digest[:]})
}

func resetPassword(ctx context.Context, tx *gorm.DB, uid, password string, temporary bool, keep []byte) error {
	salt, hash, err := derivePassword(password)
	if err != nil {
		return err
	}
	fields := map[string]any{"salt": salt, "password_hash": hash, "iterations": iterations, "must_change_password": temporary, "recovery_hash": nil}
	if err = updateAccount(ctx, tx, uid, fields); err != nil {
		return err
	}
	return removeSessions(ctx, tx, uid, keep, "")
}

func (s sessionService) recover(ctx context.Context, req recoveryRequest) error {
	name := strings.TrimSpace(req.Name)
	code := strings.TrimSpace(req.RecoveryCode)
	invalid := core.Error(400, "invalid_recovery", "账号或恢复码无效，请检查后重试")
	if !validName(name, 64) || !core.ValidID(code) {
		return invalid
	}
	digest := sha256.Sum256([]byte(code))
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 锁内消费，避免多个同时提交的恢复请求都能设置新密码。
		uid, err := lockRecovery(ctx, tx, name, digest[:])
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return invalid
		}
		if err != nil {
			return err
		}
		if err = resetPassword(ctx, tx, uid, req.Password, false, nil); err != nil {
			return err
		}
		return core.Audit(ctx, tx, uid, "user.recover", "", uid)
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
}

func verifyPassword(ctx context.Context, tx *gorm.DB, uid, password string) error {
	invalid := core.Error(400, "invalid_current_password", "当前密码不正确")
	if !validPassword(password) {
		return invalid
	}
	c, err := lockedCredential(ctx, tx, uid)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return invalid
	}
	if err != nil {
		return err
	}
	got, err := pbkdf2.Key(sha256.New, password, c.Salt, c.Rounds, 32)
	if err != nil {
		return err
	}
	if subtle.ConstantTimeCompare(got, c.Hash) != 1 {
		return invalid
	}
	return nil
}

func changePassword(ctx context.Context, tx *gorm.DB, u core.User, req passwordRequest, keep []byte) (core.User, error) {
	if err := verifyPassword(ctx, tx, u.ID, req.CurrentPassword); err != nil {
		return u, err
	}
	if req.Password == req.CurrentPassword {
		return u, core.Error(400, "invalid_password", "新密码不能与原密码相同")
	}
	if err := resetPassword(ctx, tx, u.ID, req.Password, false, keep); err != nil {
		return u, err
	}
	u.MustChangePassword = false
	return u, core.Audit(ctx, tx, u.ID, "user.password", "", u.ID)
}

// 旧账号和旧客户端用图标表示头像。固定对应关系，避免前端排序变化影响用户已选的头像。
var avatarPresets = [...]struct{ id, legacy string }{
	{"portrait-01", "🌱"},
	{"portrait-02", "🌊"},
	{"portrait-03", "🌙"},
	{"portrait-04", "☀️"},
	{"portrait-05", "🐱"},
	{"portrait-06", "🐼"},
	{"portrait-07", "🍃"},
	{"portrait-08", "📚"},
}

// 空值表示默认头像。读取未知历史值时回退到默认头像，提交未知值则拒绝写入。
func normalizeAvatar(value string) (string, bool) {
	if value == "" {
		return "", true
	}
	for _, preset := range avatarPresets {
		if value == preset.id || value == preset.legacy {
			return preset.id, true
		}
	}
	return "", false
}

func updateProfile(ctx context.Context, tx *gorm.DB, u core.User, req profileRequest) (core.User, error) {
	req.Nickname = strings.TrimSpace(req.Nickname)
	if req.Nickname == "" {
		req.Nickname = u.Name
	}
	if req.Nickname != u.Name && !validName(req.Nickname, 32) {
		return u, invalidNickname()
	}
	// 只接受本地预设头像，不加载外部图片或跨空间资源。
	avatar, ok := normalizeAvatar(req.Avatar)
	if !ok {
		return u, core.Error(400, "invalid_avatar", "请选择可用头像")
	}
	u.Nickname = req.Nickname
	u.Avatar = avatar
	if err := updateAccount(ctx, tx, u.ID, map[string]any{"nickname": u.Nickname, "avatar": u.Avatar}); err != nil {
		return u, err
	}
	return u, core.Audit(ctx, tx, u.ID, "user.profile", "", u.ID)
}

func manageAccount(ctx context.Context, tx *gorm.DB, actor core.User, uid string, req managedAccountRequest) error {
	// 管理员不能对自己执行停用与降权。当前执行人必须保持管理员且处于启用状态，
	// 会话检查已在写事务内将其行锁定，因此并发操作也不能移除最后一个有效管理员。
	if !actor.Admin || uid == actor.ID {
		return forbidden()
	}
	if err := verifyPassword(ctx, tx, actor.ID, req.CurrentPassword); err != nil {
		return err
	}
	target, err := lockManagedUser(ctx, tx, uid)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return userMissing()
	}
	if err != nil {
		return err
	}
	switch req.Action {
	case "reset":
		if target.Admin || target.Disabled {
			return forbidden()
		}
		err = resetPassword(ctx, tx, uid, req.Password, true, nil)
	case "disable", "enable":
		disable := req.Action == "disable"
		if disable == target.Disabled {
			return core.Error(409, "status_changed", "状态已变更，请刷新账号列表")
		}
		err = updateAccount(ctx, tx, uid, map[string]any{"disabled": disable})
		if err == nil && disable {
			err = expireAccountAccess(ctx, tx, actor.ID, uid)
		}
	case "promote", "demote":
		admin := req.Action == "promote"
		if target.Admin == admin || target.Disabled {
			return forbidden()
		}
		err = updateAccount(ctx, tx, uid, map[string]any{"is_admin": admin})
		if err == nil {
			err = removeSessions(ctx, tx, uid, nil, "")
		}
	default:
		return core.Error(400, "invalid_action", "请使用有效的账号操作")
	}
	if err != nil {
		return err
	}
	return core.Audit(ctx, tx, actor.ID, "user."+req.Action, "", uid)
}

func readAccountPolicy(ctx context.Context, tx *gorm.DB, u core.User) (accountPolicyResponse, error) {
	var out accountPolicyResponse
	if !u.Admin {
		return out, forbidden()
	}
	p, err := platformPolicy(ctx, tx)
	if err != nil {
		return out, err
	}
	out.accountPolicy = p
	out.ExternalShares, err = countExternalShares(ctx, tx)
	return out, err
}

func changePolicy(ctx context.Context, tx *gorm.DB, u core.User, req accountPolicy) (accountPolicyResponse, error) {
	var out accountPolicyResponse
	if !u.Admin {
		return out, forbidden()
	}
	if !validRegistration(req.Registration) || req.Version < 1 {
		return out, invalidPolicy()
	}
	if err := persistPolicy(ctx, tx, req); err != nil {
		return out, err
	}
	if !req.AllowExternal {
		if err := revokeAccountShares(ctx, tx, u.ID, "s.mode<>'members'"); err != nil {
			return out, err
		}
	}
	if err := core.Audit(ctx, tx, u.ID, "platform.policy", "", ""); err != nil {
		return out, err
	}
	return readAccountPolicy(ctx, tx, u)
}
