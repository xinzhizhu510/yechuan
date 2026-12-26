package team

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"

	"gorm.io/gorm"

	"yechuan/internal/core"
)

const iterations = 600000

type sessionService struct {
	db        *gorm.DB
	setupCode string
}

type issuedSession struct {
	user  core.User
	token string
}

func (s sessionService) status(ctx context.Context, hash []byte) (sessionResponse, error) {
	var result sessionResponse
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		user, err := sessionUser(ctx, tx, hash, false)
		if err == nil {
			result.User = &user
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		} else {
			result.Setup, err = needsSetup(ctx, tx)
			if err != nil || result.Setup {
				return err
			}
		}
		policy, err := platformPolicy(ctx, tx)
		result.Registration = policy.Registration
		return err
	}, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	return result, err
}

func (s sessionService) setup(ctx context.Context, req setupRequest, previous []byte) (issuedSession, error) {
	if s.setupCode == "" || subtle.ConstantTimeCompare([]byte(s.setupCode), []byte(req.Code)) != 1 {
		return issuedSession{}, core.Error(403, "invalid_setup_code", "请检查初始化码是否正确")
	}
	// 单例主键、管理员、审计和首次会话一并提交，防止并发请求重复初始化。
	var result issuedSession
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := reserveSetup(ctx, tx); err != nil {
			if duplicate(err) {
				return core.Error(409, "already_initialized", "初始化已完成，请直接登录")
			}
			return err
		}
		if req.Registration != "" {
			if !validRegistration(req.Registration) {
				return invalidPolicy()
			}
			if err := setInitialRegistration(ctx, tx, req.Registration); err != nil {
				return err
			}
		}
		user, err := insertUser(ctx, tx, req.Name, req.Password, "", true, true, false)
		if err != nil {
			return err
		}
		if err = core.Audit(ctx, tx, user.ID, "team.setup", "", ""); err != nil {
			return err
		}
		result, err = issue(ctx, tx, user, previous)
		return err
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return issuedSession{}, err
	}
	return result, nil
}

func slowDown() error     { return core.Error(429, "rate_limited", "尝试次数过多，请稍后再试") }
func invalidLogin() error { return core.Error(401, "invalid_login", "账号或密码不正确") }

func (s sessionService) login(ctx context.Context, req loginRequest, previous []byte) (issuedSession, error) {
	req.Name = strings.TrimSpace(req.Name)
	if !validName(req.Name, 64) || !validPassword(req.Password) {
		return issuedSession{}, invalidLogin()
	}
	c, err := readCredential(ctx, s.db, req.Name)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		// 不存在的账户也执行一次口令派生。
		c.Rounds = iterations
		c.Salt = make([]byte, 16)
	} else if err != nil {
		return issuedSession{}, err
	}
	got, err := pbkdf2.Key(sha256.New, req.Password, c.Salt, c.Rounds, 32)
	if err != nil {
		return issuedSession{}, err
	}
	if subtle.ConstantTimeCompare(got, c.Hash) != 1 || c.User.Disabled {
		return issuedSession{}, invalidLogin()
	}
	// 清理过期会话时不锁定时间范围内的空隙，允许多个客户端并发登录。
	var result issuedSession
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 高成本口令校验期间可能已改密、重置或停用，签发前在事务内重新核实。
		user, issueErr := verifiedLogin(ctx, tx, c.User.ID, c.Hash)
		if errors.Is(issueErr, gorm.ErrRecordNotFound) {
			return invalidLogin()
		}
		if issueErr != nil {
			return issueErr
		}
		result, issueErr = issue(ctx, tx, user, previous)
		return issueErr
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return issuedSession{}, err
	}
	return result, nil
}

// 数据库仅保存随机令牌摘要。调用者在失败时回滚整个登录或初始化事务。
func issue(ctx context.Context, tx *gorm.DB, u core.User, previous []byte) (issuedSession, error) {
	var random [32]byte
	rand.Read(random[:])
	token := hex.EncodeToString(random[:])
	hash := sha256.Sum256([]byte(token))
	if err := replaceSession(ctx, tx, previous, hash[:], u.ID); err != nil {
		return issuedSession{}, err
	}
	return issuedSession{user: u, token: token}, nil
}

func (s sessionService) logout(ctx context.Context, hash []byte, claimed string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 同一浏览器的其他标签页可能已经切换账号，旧标签页不能退出新会话。
		if claimed != "" {
			uid, err := lockSession(ctx, tx, hash)
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			if err == nil && uid != claimed {
				return core.Error(401, "session_changed", "账号已切换，请重新登录")
			}
		}
		return deleteSession(ctx, tx, hash)
	})
}
