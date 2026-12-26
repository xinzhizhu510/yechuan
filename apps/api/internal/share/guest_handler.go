package share

import (
	"context"
	"database/sql"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"yechuan/internal/core"
	"yechuan/internal/team"
)

// 与登录限流分离，按直连地址限制计算成本较高的分享密码校验。
type passwordWindow struct {
	mu    sync.Mutex
	seen  map[string]int
	until time.Time
}

func (w *passwordWindow) allow(addr string) bool {
	if host, _, err := net.SplitHostPort(addr); err == nil {
		addr = host
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if now := time.Now(); !now.Before(w.until) {
		w.seen = make(map[string]int)
		w.until = now.Add(time.Minute)
	}
	count := w.seen[addr]
	if count >= 20 || (count == 0 && len(w.seen) >= 4096) {
		return false
	}
	w.seen[addr]++
	return true
}

func RegisterGuest(api *gin.RouterGroup, db *gorm.DB) {
	window := new(passwordWindow)
	// 分享密钥和临时阅读凭据只出现在 JSON 请求体，避免进入路径、代理查询日志和图片地址。
	for _, action := range []string{"open", "status", "read", "asset", "export"} {
		api.POST("/shared/"+action, core.Public(func(c *gin.Context) (any, error) {
			r := c.Request
			r.Body = http.MaxBytesReader(c.Writer, r.Body, 4096)
			var open openRequest
			var read readRequest
			if action == "open" {
				if err := core.Decode(r, &open); err != nil {
					return nil, err
				}
				if open.Password != "" && !window.allow(r.RemoteAddr) {
					return nil, core.Error(429, "share_throttled", "访问密码尝试过多，请稍后再试")
				}
			} else if err := core.Decode(r, &read); err != nil {
				return nil, err
			}

			var value any
			ctx := r.Context()
			err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
				s := guestService{repo: guestRepository{tx}, identity: func(ctx context.Context, tx *gorm.DB) (core.User, error) {
					user, err := team.CurrentUser(ctx, tx, r)
					if expected := r.Header.Get("X-Expected-User"); err == nil && expected != "" && user.ID != expected {
						return core.User{}, core.Error(401, "session_changed", "账号已切换，请重新登录")
					}
					return user, err
				}}
				var err error
				if action == "open" {
					value, err = s.open(ctx, open)
				} else {
					value, err = s.read(ctx, read, action)
				}
				return err
			}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
			return value, err
		}))
	}
}
