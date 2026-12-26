package transfer

import (
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"yechuan/internal/core"
	"yechuan/internal/team"
)

// 使用流式 multipart 读取，不经过可能写入临时目录的 ParseMultipartForm。
// 文件和确认字段各限一次，禁止后面的同名字段替换预览时的输入。
func readUpload(r *http.Request, confirm bool) (upload, error) {
	var in upload
	reader, err := r.MultipartReader()
	invalid := invalidArchive("请上传一个 Markdown 文件或文集 ZIP，并检查导入字段")
	if err != nil {
		return in, invalid
	}
	seen := map[string]bool{}
	for {
		part, err := reader.NextRawPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return in, formError(err)
		}
		field := part.FormName()
		if seen[field] {
			return in, invalid
		}
		seen[field] = true
		limit := 1024
		switch field {
		case "file":
			in.filename = part.FileName()
			if in.filename == "" || len(in.filename) > 255 || !utf8.ValidString(in.filename) {
				return in, invalid
			}
			limit = maxArchiveSize
		case "token", "name":
			if !confirm || part.FileName() != "" {
				return in, invalid
			}
		default:
			return in, invalid
		}
		data, err := io.ReadAll(io.LimitReader(part, int64(limit+1)))
		if err != nil {
			return in, formError(err)
		}
		if len(data) > limit {
			if field == "file" {
				return in, archiveLimit("上传文件不能超过 32 MiB")
			}
			return in, invalid
		}
		switch field {
		case "file":
			in.content = data
		case "token":
			in.token = string(data)
		case "name":
			in.name = string(data)
		}
	}
	if !seen["file"] || confirm && (!seen["name"] || !seen["token"]) {
		return in, invalid
	}
	return in, nil
}
func formError(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return archiveLimit("上传文件不能超过 32 MiB")
	}
	return invalidArchive("上传内容不完整，请检查原文件后重试")
}

func Register(api *gin.RouterGroup, db *gorm.DB) {
	var key previewKey
	rand.Read(key[:])
	// 只在处理大文件时占用额度。限制同时解包数量，避免影响工作区日常读写。
	slots := make(chan struct{}, 2)
	limit := func(h gin.HandlerFunc) gin.HandlerFunc {
		return func(c *gin.Context) {
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			default:
				core.WriteError(c, core.Error(429, "transfer_busy", "正在处理其他文集，请稍后重试"))
				return
			}
			ctl := http.NewResponseController(c.Writer)
			_ = ctl.SetWriteDeadline(time.Now().Add(110 * time.Second))
			if c.Request.Method == http.MethodPost {
				_ = ctl.SetReadDeadline(time.Now().Add(85 * time.Second))
			}
			h(c)
		}
	}
	// 预览凭据仅在本进程有效。串行化最后的名称检查与提交，解析文件时不占文集锁。
	writer := make(chan struct{}, 1)
	for _, action := range []string{"preview", "confirm"} {
		api.POST("/imports/"+action, limit(core.Multipart(func(c *gin.Context) (any, error) {
			r := c.Request
			ctx := r.Context()
			user, err := team.CurrentUser(ctx, db, r)
			if err != nil {
				return nil, err
			}
			if expected := c.GetHeader("X-Expected-User"); expected != "" && expected != user.ID {
				return nil, core.Error(401, "session_changed", "账号已切换，请重新登录")
			}
			if err = team.RequireCreate(ctx, db, user.ID, false); err != nil {
				return nil, err
			}
			confirm := action == "confirm"
			in, err := readUpload(r, confirm)
			if err != nil {
				return nil, err
			}
			plan, err := key.prepare(ctx, importRepository{db, user.ID}, in, confirm)
			if err != nil {
				return nil, err
			}
			if !confirm {
				return key.preview(plan, core.ScopeKey(ctx, user.ID)), nil
			}
			select {
			case writer <- struct{}{}:
				defer func() { <-writer }()
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			return core.RunProtected(c, db, team.CurrentUser, func(_ *gin.Context, tx *gorm.DB, u core.User) (any, error) {
				return key.confirm(ctx, tx, u, in, plan)
			})
		}, maxArchiveSize+(64<<10))))
	}
	protected := core.Protected(db, team.CurrentUser)
	group := api.Group("/books/:book")
	group.POST("/copy-to-space", limit(core.TransferDownload(db, team.CurrentUser, func(c *gin.Context, tx *gorm.DB, user core.User) (any, error) {
		var in copyRequest
		if err := core.Decode(c.Request, &in); err != nil {
			return nil, err
		}
		return key.copyToTeam(c.Request.Context(), tx, user, c.Param("book"), in)
	})))
	core.GET(group, "/export", limit(core.TransferDownload(db, team.CurrentUser, func(c *gin.Context, tx *gorm.DB, user core.User) (any, error) {
		query, err := url.ParseQuery(c.Request.URL.RawQuery)
		if err != nil || len(query) > 1 || len(query) == 1 && len(query["scope"]) != 1 {
			return nil, core.Error(400, "invalid_export_scope", "请指定一种导出版本")
		}
		return exportBook(c.Request.Context(), tx, user, c.Param("book"), query.Get("scope"))
	})))
	for _, suffix := range []string{"", "/source"} {
		handler := func(c *gin.Context, tx *gorm.DB, user core.User) (any, error) {
			return (importRepository{tx, user.ID}).history(c.Request.Context(), c.Param("book"), suffix != "")
		}
		h := protected(handler)
		if suffix != "" {
			h = limit(core.TransferDownload(db, team.CurrentUser, handler))
		}
		core.GET(group, "/import"+suffix, h)
	}
}
