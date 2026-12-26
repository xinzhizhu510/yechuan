package assist

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"yechuan/internal/aiadmin"
	"yechuan/internal/aiprovider"
	"yechuan/internal/core"
	"yechuan/internal/team"
)

func scope(c *gin.Context, u core.User) target {
	return target{uid: u.ID, book: c.Param("book"), node: c.Param("node"), session: team.SessionBinding(c.Request)}
}

type handler struct {
	db     *gorm.DB
	client aiprovider.Client
}

func Register(api *gin.RouterGroup, db *gorm.DB, client aiprovider.Client) {
	h := handler{db, client}
	group := api.Group("/books/:book/nodes/:node/assist")
	protected := core.Protected(db, team.CurrentUser)
	core.GET(group, "", protected(status))
	group.POST("/preview", protected(previewHandler))
	group.POST("/generate", core.Long(h.generate))
	group.POST("/plan", protected(adoptHandler(false)))
	group.POST("/apply", protected(adoptHandler(true)))
}

func status(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
	t := scope(c, u)
	ctx := c.Request.Context()
	doc, _, err := t.load(ctx, tx, input{}, false)
	if err != nil {
		return nil, err
	}
	service, err := aiadmin.Status(ctx, tx, u.ID, t.book)
	if err != nil {
		return nil, err
	}
	return gin.H{"version": doc.Version, "service": service, "actions": actions, "templates": slices.Sorted(maps.Keys(templates)),
		"styles": slices.Sorted(maps.Keys(styles)), "limits": gin.H{"topic": 200, "instruction": 500, "sourceBytes": maxSource, "references": maxReferences, "continueChars": 1500}}, nil
}

func previewHandler(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
	var in input
	if err := core.Decode(c.Request, &in); err != nil {
		return nil, err
	}
	w, err := scope(c, u).prepare(c.Request.Context(), tx, in)
	if err != nil {
		return nil, err
	}
	w.preview.Token, w.preview.Expires = w.issue("generate", candidate{})
	return w.preview, nil
}

func adoptHandler(save bool) core.Handler {
	return func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
		var in adoption
		if err := core.Decode(c.Request, &in); err != nil {
			return nil, err
		}
		return scope(c, u).adopt(c.Request.Context(), tx, in, save)
	}
}

type job struct {
	w     *work
	lease aiadmin.Lease
}

func reserve(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
	var req generateRequest
	if err := core.Decode(c.Request, &req); err != nil {
		return nil, err
	}
	if !req.Confirmed {
		return nil, invalid("请先核对并确认预览内容")
	}
	ctx := c.Request.Context()
	w, err := scope(c, u).prepare(ctx, tx, req.Input)
	if err != nil {
		return nil, err
	}
	if err = w.verify("generate", req.PreviewToken, candidate{}); err != nil {
		return nil, err
	}
	j := job{w: w}
	if err = w.check(ctx, tx); err != nil {
		return nil, err
	}
	if !w.preview.Local {
		j.lease, err = aiadmin.Reserve(ctx, tx, u.ID, w.book, w.in.Action, w.preview.Service.Revision, c.Writer.Header().Get("X-Request-Id"))
	}
	return j, err
}

// 在模型调用期间释放所有锁。长流间歇复核，最终票据签发前总是复核。
func (h handler) recheck(c *gin.Context, w *work) error {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	return h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		u, err := team.CurrentUser(ctx, tx, c.Request)
		if err != nil {
			return err
		}
		if u.ID != w.uid {
			return core.Error(401, "session_changed", "账号已变更，请重新登录")
		}
		current, err := w.target.prepare(ctx, tx, w.in)
		if err != nil {
			return err
		}
		if current.binding != w.binding {
			return core.Error(409, "ai_confirmation_changed", "文档权限或模型配置已变化，请重新预览")
		}
		return w.check(ctx, tx)
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
}

func send(c *gin.Context, kind string, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if _, err = fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", kind, raw); err != nil {
		return err
	}
	c.Writer.Flush()
	return c.Request.Context().Err()
}

func (h handler) generate(c *gin.Context) (any, error) {
	value, err := core.RunProtected(c, h.db, team.CurrentUser, reserve)
	if err != nil {
		return nil, err
	}
	j := value.(job)
	stream := c.GetHeader("Accept") == "text/event-stream"
	if stream {
		c.Header("Content-Type", "text/event-stream; charset=utf-8")
		c.Header("X-Accel-Buffering", "no")
		c.Header("X-Content-Type-Options", "nosniff")
	}
	out, err := h.run(c, j, stream)
	if !stream {
		return out, err
	}
	if err != nil {
		code, msg := core.PublicProblem(err)
		return nil, send(c, "error", gin.H{"code": code, "message": msg, "requestId": c.Writer.Header().Get("X-Request-Id")})
	}
	return nil, send(c, "done", out)
}

func (h handler) run(c *gin.Context, j job, stream bool) (out proposal, err error) {
	ctx := c.Request.Context()
	w := j.w
	var result aiprovider.Result
	if !w.preview.Local {
		defer func() {
			code := "success"
			if err != nil {
				code, _ = core.PublicProblem(err)
			}
			if errors.Is(ctx.Err(), context.Canceled) {
				code = "ai_cancelled"
			}
			if finishErr := aiadmin.Finish(ctx, h.db, j.lease, result.Usage, code); finishErr != nil && err == nil {
				err = finishErr
			}
		}()
	}
	var emit func(string) error
	if stream {
		if err = send(c, "start", gin.H{"action": w.in.Action, "requestId": c.Writer.Header().Get("X-Request-Id")}); err != nil {
			return out, err
		}
		last := time.Now()
		length := 0
		emit = func(text string) error {
			if time.Since(last) > 2*time.Second {
				if checkErr := h.recheck(c, w); checkErr != nil {
					return checkErr
				}
				last = time.Now()
			}
			length += len(text)
			if w.in.Action == "format" || w.in.Action == "titles" || w.in.Action == "generate" {
				return send(c, "progress", gin.H{"bytes": length})
			}
			return send(c, "delta", gin.H{"text": text})
		}
	}
	if !w.preview.Local {
		result, err = h.client.Complete(ctx, j.lease.Config, aiprovider.Request{System: w.preview.System, Prompt: w.preview.Prompt}, emit)
		if err != nil {
			return out, err
		}
	}
	if err = ctx.Err(); err != nil {
		return out, err
	}
	out, err = w.proposal(result.Text)
	if err != nil {
		return out, err
	}
	if err = h.recheck(c, w); err != nil {
		return proposal{}, err
	}
	return out, nil
}
