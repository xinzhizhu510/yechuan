package team

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"gorm.io/gorm"

	"yechuan/internal/core"
)

func validName(s string, limit int) bool {
	return s != "" && utf8.RuneCountInString(s) <= limit && strings.IndexFunc(s, unicode.IsControl) == -1
}

func validPassword(s string) bool { return len(s) >= 10 && len(s) <= 72 && strings.TrimSpace(s) != "" }

func forbidden() error { return core.Error(403, "forbidden", "无权执行此操作") }

func insertUser(ctx context.Context, tx *gorm.DB, name, password, nickname string, admin, canCreate, temporary bool) (core.User, error) {
	name = strings.TrimSpace(name)
	if !validName(name, 64) {
		return core.User{}, core.Error(400, "invalid_name", "账号需为 1 到 64 个字符")
	}
	nickname = strings.TrimSpace(nickname)
	if nickname == "" {
		nickname = name
	} else if !validName(nickname, 32) {
		return core.User{}, invalidNickname()
	}
	salt, hash, err := derivePassword(password)
	if err != nil {
		return core.User{}, err
	}
	u := core.User{ID: core.ID(), Name: name, Nickname: nickname, Admin: admin, CanCreate: canCreate, MustChangePassword: temporary}

	err = storeUser(ctx, tx, u, salt, hash)
	if duplicate(err) {
		return core.User{}, core.Error(409, "name_taken", "此账号名不可用，请换一个")
	}
	return u, err
}

func invalidNickname() error {
	return core.Error(400, "invalid_nickname", "昵称需为 1 到 32 个字符，不能包含控制字符")
}

func derivePassword(password string) ([]byte, []byte, error) {
	if !validPassword(password) {
		return nil, nil, core.Error(400, "invalid_password", "密码长度需为 10 到 72 字节，不能全为空白")
	}
	var salt [16]byte
	rand.Read(salt[:])
	hash, err := pbkdf2.Key(sha256.New, password, salt[:], iterations, 32)
	return salt[:], hash, err
}

func users(ctx context.Context, tx *gorm.DB, u core.User, q listQuery) (pageResponse[core.User], error) {
	if !u.Admin {
		return pageResponse[core.User]{}, forbidden()
	}
	return queryUsers(ctx, tx, q)
}

func createUser(ctx context.Context, tx *gorm.DB, u core.User, req createUserRequest) error {
	if !u.Admin {
		return forbidden()
	}
	user, err := insertUser(ctx, tx, req.Name, req.Password, "", false, req.CanCreate, true)
	if err != nil {
		return err
	}
	return core.Audit(ctx, tx, u.ID, "user.create", "", user.ID)
}

func grantCreator(ctx context.Context, tx *gorm.DB, u core.User, id string, req creatorRequest) error {
	if !u.Admin {
		return forbidden()
	}
	if req.CanCreate == nil {
		return core.Error(400, "invalid_permission", "请选择是否允许创建团队")
	}
	admin, err := lockAccount(ctx, tx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return userMissing()
	}
	if err != nil {
		return err
	}
	if admin {
		return forbidden()
	}
	if err = setCreatePermission(ctx, tx, id, *req.CanCreate); err != nil {
		return err
	}
	action := "user.revoke_create"
	if *req.CanCreate {
		action = "user.grant_create"
	}
	return core.Audit(ctx, tx, u.ID, action, "", id)
}

func userMissing() error {
	return core.Error(404, "user_not_found", "未找到该账号，请检查名称")
}

func userID(ctx context.Context, tx *gorm.DB, name string) (string, error) {
	name = strings.TrimSpace(name)
	if !validName(name, 64) {
		return "", userMissing()
	}

	id, err := findUserID(ctx, tx, name)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", userMissing()
	}
	return id, err
}
