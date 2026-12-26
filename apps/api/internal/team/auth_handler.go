package team

import (
	"context"
	"crypto/sha256"
	"errors"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"yechuan/internal/core"
)

const sessionCookie = "yechuan_session"
const sessionSeconds = 7 * 24 * 60 * 60

type auth struct {
	sessions sessionService
	mu       sync.Mutex
	attempts map[string]int
	reset    time.Time
}

// 仅使用直连地址，忽略客户端可伪造的转发头。单机短窗口限流，限制键的数量。
func (a *auth) allow(r *http.Request) bool {
	return a.allowAction(r, "login")
}

func (a *auth) allowAction(r *http.Request, action string) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	host = action + "/" + host
	a.mu.Lock()
	defer a.mu.Unlock()
	if now := time.Now(); !now.Before(a.reset) {
		a.attempts = make(map[string]int)
		a.reset = now.Add(time.Minute)
	}
	n := a.attempts[host]
	if n >= 20 || n == 0 && len(a.attempts) >= 4096 {
		return false
	}
	a.attempts[host] = n + 1
	return true
}

// SessionBinding 仅用于绑定短期预览凭证，禁止返回给客户端或写入日志。
func SessionBinding(r *http.Request) []byte { return digest(r) }

func digest(r *http.Request) []byte {
	c, err := r.Cookie(sessionCookie)
	if err != nil || len(c.Value) != 64 {
		return nil
	}
	hash := sha256.Sum256([]byte(c.Value))
	return hash[:]
}

func setSession(w http.ResponseWriter, r *http.Request, token string, age int) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: token, Path: "/api", MaxAge: age, HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil || os.Getenv("YECHUAN_SECURE_COOKIE") == "true"})
}

func CurrentUser(ctx context.Context, tx *gorm.DB, r *http.Request) (core.User, error) {
	u, err := currentAccount(ctx, tx, r)
	if err == nil && u.MustChangePassword {
		return core.User{}, core.Error(403, "password_required", "请先更换临时密码")
	}
	return u, err
}

func currentAccount(ctx context.Context, tx *gorm.DB, r *http.Request) (core.User, error) {
	u, err := sessionUser(ctx, tx, digest(r), r.Method == http.MethodPost)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return u, core.Error(401, "unauthenticated", "请先登录")
	}
	return u, err
}

func (a *auth) session(c *gin.Context) (any, error) {
	return a.sessions.status(c.Request.Context(), digest(c.Request))
}

func (a *auth) setup(c *gin.Context) (any, error) {
	var req setupRequest
	if err := core.Decode(c.Request, &req); err != nil {
		return nil, err
	}
	if !a.allow(c.Request) {
		return nil, slowDown()
	}
	result, err := a.sessions.setup(deviceContext(c.Request), req, digest(c.Request))
	return sendSession(c.Writer, c.Request, result, err)
}

func (a *auth) login(c *gin.Context) (any, error) {
	var req loginRequest
	if err := core.Decode(c.Request, &req); err != nil {
		return nil, err
	}
	if !a.allow(c.Request) {
		return nil, slowDown()
	}
	result, err := a.sessions.login(deviceContext(c.Request), req, digest(c.Request))
	return sendSession(c.Writer, c.Request, result, err)
}

// 只有数据库提交成功后，才将新令牌通过 HttpOnly Cookie 交给浏览器。
func sendSession(w http.ResponseWriter, r *http.Request, result issuedSession, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	setSession(w, r, result.token, sessionSeconds)
	return result.user, nil
}

func (a *auth) logout(c *gin.Context) (any, error) {
	if err := a.sessions.logout(c.Request.Context(), digest(c.Request), c.GetHeader("X-Expected-User")); err != nil {
		return nil, err
	}
	setSession(c.Writer, c.Request, "", -1)
	return nil, nil
}
