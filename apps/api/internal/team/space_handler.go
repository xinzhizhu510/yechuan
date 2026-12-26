package team

import (
	"context"
	"net/url"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"yechuan/internal/core"
)

type spaceRoute struct{ id, item string }
type spaceEmpty struct{}
type spacePreview struct {
	Code string `json:"code"`
}

func registerSpaces(api *gin.RouterGroup, db *gorm.DB) {
	protect := core.Protected(db, CurrentUser)
	core.GET(api, "/spaces", protect(func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
		return (spaceService{tx, u}).list(c.Request.Context())
	}))
	api.POST("/spaces", protect(spaceCommand(spaceService.create)))
	api.POST("/spaces/:id/preference", protect(spaceCommand(spaceService.preference)))
	api.POST("/spaces/:id/settings", protect(spaceCommand(spaceService.settings)))
	core.GET(api, "/spaces/:id/summary", protect(spaceList(spaceService.summary)))
	core.GET(api, "/spaces/:id/members", protect(spaceList(spaceService.members)))
	api.POST("/spaces/:id/members/:item", protect(spaceCommand(spaceService.changeMember)))
	api.POST("/spaces/:id/leave", protect(spaceCommand(spaceService.leave)))
	api.POST("/spaces/:id/invites", protect(spaceCommand(spaceService.invite)))
	core.GET(api, "/spaces/:id/invites", protect(spaceList(spaceService.invites)))
	api.POST("/spaces/:id/invites/:item/revoke", protect(spaceCommand(spaceService.revoke)))
	api.POST("/space-invites/preview", core.Public(func(c *gin.Context) (any, error) {
		var p spacePreview
		if err := core.Decode(c.Request, &p); err != nil {
			return nil, err
		}
		return previewSpaceInvite(c.Request.Context(), db, p.Code)
	}))
	api.POST("/space-invites/join", protect(spaceCommand(spaceService.join)))
	api.POST("/space-invites/:item/decline", protect(spaceCommand(spaceService.decline)))
	core.GET(api, "/space-invites", protect(spaceList(spaceService.invites)))
	core.GET(api, "/space-requests", protect(spaceList(spaceService.requests)))
	api.POST("/space-requests/:item/withdraw", protect(spaceCommand(spaceService.withdraw)))
	core.GET(api, "/spaces/:id/requests", protect(spaceList(spaceService.requests)))
	api.POST("/spaces/:id/requests/:item", protect(spaceCommand(spaceService.decide)))
	core.GET(api, "/spaces/:id/assets", protect(spaceList(spaceService.assets)))
	api.POST("/spaces/:id/transfers", protect(spaceCommand(spaceService.transfer)))
	core.GET(api, "/spaces/:id/transfers", protect(spaceList(spaceService.transfers)))
	api.POST("/spaces/:id/transfers/:item", protect(spaceCommand(spaceService.finishTransfer)))
	core.GET(api, "/spaces/:id/audit", protect(spaceList(spaceService.logs)))
	api.POST("/spaces/:id/lifecycle", protect(spaceCommand(spaceService.lifecycle)))
	core.GET(api, "/admin/spaces", protect(spaceList(spaceService.adminList)))
	api.POST("/admin/spaces/:id", protect(spaceCommand(spaceService.adminChange)))
}

func parseSpaceRoute(c *gin.Context) (spaceRoute, error) {
	r := spaceRoute{id: c.Param("id"), item: c.Param("item")}
	if r.id != "" && !core.ValidID(r.id) || r.item != "" && !core.ValidID(r.item) {
		return r, spaceMissing()
	}
	return r, nil
}
func spaceCommand[T any](fn func(spaceService, context.Context, spaceRoute, T) (any, error)) core.Handler {
	return func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
		r, err := parseSpaceRoute(c)
		if err != nil {
			return nil, err
		}
		var req T
		if err = core.Decode(c.Request, &req); err != nil {
			return nil, err
		}
		return fn(spaceService{tx, u}, c.Request.Context(), r, req)
	}
}
func spaceList(fn func(spaceService, context.Context, spaceRoute, spaceQuery) (any, error)) core.Handler {
	return func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
		r, err := parseSpaceRoute(c)
		if err != nil {
			return nil, err
		}
		q, err := parseSpaceQuery(c.Request.URL.RawQuery)
		if err != nil {
			return nil, err
		}
		return fn(spaceService{tx, u}, c.Request.Context(), r, q)
	}
}
func parseSpaceQuery(raw string) (spaceQuery, error) {
	base, err := parseListQuery(raw)
	if err != nil {
		return spaceQuery{}, err
	}
	if base.Page == 0 {
		base.Page = 1
		base.Size = 20
	}
	values, err := url.ParseQuery(raw)
	if err != nil {
		return spaceQuery{}, invalidPage()
	}
	q := spaceQuery{listQuery: base, action: values.Get("action"), from: values.Get("from"), to: values.Get("to"), userID: values.Get("userId")}
	for _, date := range []string{q.from, q.to} {
		if date != "" {
			if _, err = time.Parse(time.DateOnly, date); err != nil {
				return q, invalidPage()
			}
		}
	}
	if q.userID != "" && !core.ValidID(q.userID) || q.from != "" && q.to != "" && q.from > q.to {
		return q, invalidPage()
	}
	return q, nil
}
