// Package core 统一处理团队接口的请求边界、事务、审计及幂等校验。
package core

import (
	"context"
	"crypto/rand"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"

	"yechuan/internal/storage"
)

type User struct {
	ID                 string `json:"id" gorm:"column:id;primaryKey"`
	Name               string `json:"name" gorm:"column:name"`
	Nickname           string `json:"nickname" gorm:"column:nickname"`
	Avatar             string `json:"avatar" gorm:"column:avatar"`
	Disabled           bool   `json:"disabled" gorm:"column:disabled"`
	MustChangePassword bool   `json:"mustChangePassword" gorm:"column:must_change_password"`
	PersonalShare      bool   `json:"personalShare" gorm:"column:personal_share"`
	Admin              bool   `json:"admin" gorm:"column:is_admin"`
	CanCreate          bool   `json:"canCreate" gorm:"column:can_create"`
}

type Handler func(*gin.Context, *gorm.DB, User) (any, error)
type PublicHandler func(*gin.Context) (any, error)

type Authenticator func(context.Context, *gorm.DB, *http.Request) (User, error)

func ID() string {
	var b [16]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

type problem struct {
	Status    int    `json:"-"`
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"requestId"`
}

func (p *problem) Error() string { return p.Message }
func Error(status int, code, message string) error {
	return &problem{Status: status, Code: code, Message: message}
}

func Decode(r *http.Request, dst any) error {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	err := d.Decode(&dst)
	var limit *http.MaxBytesError
	if errors.As(err, &limit) {
		return Error(http.StatusRequestEntityTooLarge, "payload_too_large", "请求内容超过大小限制")
	}
	if err != nil || dst == nil || d.Decode(new(any)) != io.EOF {
		return Error(400, "invalid_json", "请求内容或字段有误")
	}
	return nil
}

var validID = regexp.MustCompile("^[a-f0-9]{32}$")

func ValidID(id string) bool { return validID.MatchString(id) }

var validOp = regexp.MustCompile("^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$")
var csrf = http.NewCrossOriginProtection()

// File 在鉴权事务提交后输出。仅允许列出的图片类型内联，其他用户文件一律下载。
type File struct {
	Name, MediaType string
	Data            []byte
}

func (f File) write(w http.ResponseWriter) {
	disposition := "attachment"
	switch f.MediaType {
	case "image/png", "image/jpeg", "image/gif":
		disposition = "inline"
	default:
		if f.MediaType != "application/zip" {
			f.MediaType = "application/octet-stream"
		}
	}
	h := w.Header()
	h.Set("Content-Type", f.MediaType)
	h.Set("Content-Length", strconv.Itoa(len(f.Data)))
	h.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": f.Name}))
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'; frame-ancestors 'none'")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(f.Data)
}

// GET 同时保留旧客户端使用的 HEAD 接口，两个请求经过相同的授权。
func GET(routes gin.IRoutes, path string, h gin.HandlerFunc) {
	routes.GET(path, h)
	routes.HEAD(path, h)
}

func Public(h PublicHandler) gin.HandlerFunc {
	return respond(h, "application/json", 7<<20, 15*time.Second)
}

// Long 仅对有独立时限的模型请求延长写响应时间，仍执行普通 JSON 的来源与大小检查。
func Long(h PublicHandler) gin.HandlerFunc {
	return respond(func(c *gin.Context) (any, error) {
		_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(110 * time.Second))
		return h(c)
	}, "application/json", 7<<20, 105*time.Second)
}

// PublicProblem 为已开始的事件流提取可安全公开的错误信息。
func PublicProblem(err error) (string, string) {
	var p *problem
	if errors.As(err, &p) {
		return p.Code, p.Message
	}
	return "internal_error", "操作未完成，请稍后重试"
}

// Multipart 仅限迁移接口，保留普通接口的类型、大小、超时和同源检查。
func Multipart(h PublicHandler, maxBytes int64) gin.HandlerFunc {
	return respond(h, "multipart/form-data", maxBytes, 100*time.Second)
}

func respond(h PublicHandler, mediaType string, maxBytes int64, timeout time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Header("Cache-Control", "no-store")
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		if err := validate(c, mediaType); err != nil {
			WriteError(c, err)
			return
		}
		value, err := h(c)
		if c.Writer.Written() {
			return
		}
		if err != nil {
			WriteError(c, err)
			return
		}
		if value == nil {
			value = struct{}{}
		}
		if file, ok := value.(File); ok {
			file.write(c.Writer)
			return
		}
		c.JSON(http.StatusOK, value)
	}
}

func validate(c *gin.Context, mediaType string) error {
	r := c.Request
	if r.Method == http.MethodPost {
		media, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
		if csrf.Check(r) != nil {
			return Error(403, "origin", "请从当前站点操作")
		}
		if err != nil || media != mediaType {
			return Error(415, "media_type", "请使用 "+mediaType+" 请求")
		}
	}
	for _, param := range c.Params {
		switch param.Key {
		case "uid", "book", "node", "asset":
			if !ValidID(param.Value) {
				return Error(404, "not_found", "资源不存在")
			}
		}
	}
	return nil
}

// WriteError 只输出已知的业务提示。未知错误不回显内部地址、SQL 或原始请求。
func WriteError(c *gin.Context, err error) {
	rid := c.Writer.Header().Get("X-Request-Id")
	switch {
	case errors.Is(err, storage.ErrSettingsKey):
		err = Error(503, "storage_key", storage.ErrSettingsKey.Error())
	case errors.Is(err, storage.ErrUnavailable):
		err = Error(503, "file_storage_unavailable", storage.ErrUnavailable.Error())
	case errors.Is(err, storage.ErrIntegrity):
		err = Error(503, "file_integrity", storage.ErrIntegrity.Error())
	}
	var p *problem
	if !errors.As(err, &p) {
		p = &problem{Status: 500, Code: "internal_error", Message: "操作未完成，请稍后重试"}
		var dbErr *mysql.MySQLError
		var network net.Error
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, driver.ErrBadConn) || errors.As(err, &network) {
			p = &problem{Status: 503, Code: "unavailable", Message: "服务暂时不可用，请稍后重试"}
		}
		if errors.As(err, &dbErr) {
			slog.Error("数据库操作失败", "requestId", rid, "number", dbErr.Number)
		}
	}
	c.Header("Cache-Control", "no-store")
	c.AbortWithStatusJSON(p.Status, problem{Code: p.Code, Message: p.Message, RequestID: rid})
}

// Protected 只在事务已成功提交后响应，避免提前返回写入结果或附件数据。
func Protected(db *gorm.DB, authenticate Authenticator) func(Handler) gin.HandlerFunc {
	return func(h Handler) gin.HandlerFunc {
		return Public(func(c *gin.Context) (any, error) {
			return RunProtected(c, db, authenticate, h)
		})
	}
}

// TransferDownload 仅用于有限流和独立响应期限的大文件下载，允许读取多份远程附件。
func TransferDownload(db *gorm.DB, authenticate Authenticator, h Handler) gin.HandlerFunc {
	return respond(func(c *gin.Context) (any, error) {
		return RunProtected(c, db, authenticate, h)
	}, "application/json", 7<<20, 100*time.Second)
}

// RunProtected 允许在读取大文件后开启写事务，落库前重新验证会话、账号与操作号。
func RunProtected(c *gin.Context, db *gorm.DB, authenticate Authenticator, h Handler) (any, error) {
	r := c.Request
	ctx := r.Context()
	command := operation{write: r.Method == http.MethodPost, claimed: c.GetHeader("X-Expected-User"), key: c.GetHeader("X-Operation-Id")}
	return command.run(ctx, db, func(tx *gorm.DB) (User, error) { return authenticate(ctx, tx, r) }, func(tx *gorm.DB, u User) (any, error) { return h(c, tx, u) })
}
