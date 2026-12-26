package team

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"yechuan/internal/core"
)

func registerAccounts(api *gin.RouterGroup, db *gorm.DB, a *auth) {
	api.POST("/register", core.Public(a.register))
	api.POST("/recover", core.Public(a.recover))
	// 临时密码会话仅能更换密码，其他所有受保护路由仍统一使用 CurrentUser。
	api.POST("/account/password", core.Protected(db, currentAccount)(a.limited(changeOwnPassword)))
	protected := core.Protected(db, CurrentUser)
	api.POST("/account/profile", protected(changeProfile))
	api.POST("/account/recovery", protected(a.limited(rotateRecovery)))
	core.GET(api, "/account/devices", protected(listDevices))
	api.POST("/account/devices", protected(endDevices))
	api.POST("/users/:uid/manage", protected(a.limited(administrateAccount)))
	core.GET(api, "/admin/account-policy", protected(viewPolicy))
	api.POST("/admin/account-policy", protected(savePolicy))
}

func (a *auth) limited(h core.Handler) core.Handler {
	return func(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
		if !a.allowAction(c.Request, "password") {
			return nil, slowDown()
		}
		return h(c, tx, u)
	}
}

// 设备只持久化有限的浏览器和平台分类，不保存来源 IP 或原始 User-Agent。
func deviceContext(r *http.Request) context.Context {
	ua := r.UserAgent()
	browser, platform := "其他客户端", ""
	switch {
	case strings.Contains(ua, "Edg/"):
		browser = "Edge"
	case strings.Contains(ua, "Firefox/"):
		browser = "Firefox"
	case strings.Contains(ua, "Chrome/") || strings.Contains(ua, "CriOS/"):
		browser = "Chrome"
	case strings.Contains(ua, "Safari/"):
		browser = "Safari"
	}
	switch {
	case strings.Contains(ua, "Android"):
		platform = "Android"
	case strings.Contains(ua, "iPhone") || strings.Contains(ua, "iPad"):
		platform = "iOS"
	case strings.Contains(ua, "Windows"):
		platform = "Windows"
	case strings.Contains(ua, "Macintosh"):
		platform = "macOS"
	case strings.Contains(ua, "Linux"):
		platform = "Linux"
	}
	if platform != "" {
		browser += " · " + platform
	}
	return context.WithValue(r.Context(), deviceKey{}, browser)
}

type recoveryResponse struct {
	Code string `json:"recoveryCode"`
}
type registrationResponse struct {
	User core.User `json:"user"`
	recoveryResponse
}

func (a *auth) register(c *gin.Context) (any, error) {
	var req registrationRequest
	if err := core.Decode(c.Request, &req); err != nil {
		return nil, err
	}
	if !a.allowAction(c.Request, "register") {
		return nil, slowDown()
	}
	issued, code, err := a.sessions.register(deviceContext(c.Request), req, digest(c.Request))
	if err != nil {
		return nil, err
	}
	setSession(c.Writer, c.Request, issued.token, sessionSeconds)
	return registrationResponse{User: issued.user, recoveryResponse: recoveryResponse{Code: code}}, nil
}

func (a *auth) recover(c *gin.Context) (any, error) {
	var req recoveryRequest
	if err := core.Decode(c.Request, &req); err != nil {
		return nil, err
	}
	if !a.allowAction(c.Request, "recover") {
		return nil, slowDown()
	}
	return nil, a.sessions.recover(c.Request.Context(), req)
}

func changeOwnPassword(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
	var req passwordRequest
	if err := core.Decode(c.Request, &req); err != nil {
		return nil, err
	}
	return changePassword(c.Request.Context(), tx, u, req, digest(c.Request))
}
func changeProfile(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
	var req profileRequest
	if err := core.Decode(c.Request, &req); err != nil {
		return nil, err
	}
	return updateProfile(c.Request.Context(), tx, u, req)
}
func rotateRecovery(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
	var req struct {
		CurrentPassword string `json:"currentPassword"`
	}
	if err := core.Decode(c.Request, &req); err != nil {
		return nil, err
	}
	ctx := c.Request.Context()
	if err := verifyPassword(ctx, tx, u.ID, req.CurrentPassword); err != nil {
		return nil, err
	}
	code, err := newRecoveryCode(ctx, tx, u.ID)
	if err != nil {
		return nil, err
	}
	return recoveryResponse{Code: code}, core.Audit(ctx, tx, u.ID, "user.recovery", "", u.ID)
}
func listDevices(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
	return devicesFor(c.Request.Context(), tx, u.ID, digest(c.Request))
}
func endDevices(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
	var req struct {
		ID     string `json:"id"`
		Others bool   `json:"others"`
	}
	if err := core.Decode(c.Request, &req); err != nil {
		return nil, err
	}
	if (req.Others && req.ID != "") || (!req.Others && !core.ValidID(req.ID)) {
		return nil, core.Error(400, "invalid_device", "请选择要退出的设备")
	}
	ctx := c.Request.Context()
	if err := removeSessions(ctx, tx, u.ID, digest(c.Request), req.ID); err != nil {
		return nil, err
	}
	return nil, core.Audit(ctx, tx, u.ID, "user.end_sessions", "", u.ID)
}

func administrateAccount(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
	var req managedAccountRequest
	if err := core.Decode(c.Request, &req); err != nil {
		return nil, err
	}
	return nil, manageAccount(c.Request.Context(), tx, u, c.Param("uid"), req)
}

func viewPolicy(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
	return readAccountPolicy(c.Request.Context(), tx, u)
}
func savePolicy(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
	var req struct {
		Registration     string `json:"registration"`
		AllowTeams       *bool  `json:"allowTeams"`
		DefaultCanCreate *bool  `json:"defaultCanCreate"`
		AllowExternal    *bool  `json:"allowExternal"`
		Version          int    `json:"version"`
	}
	if err := core.Decode(c.Request, &req); err != nil {
		return nil, err
	}
	if !u.Admin {
		return nil, forbidden()
	}
	if req.AllowTeams == nil || req.DefaultCanCreate == nil || req.AllowExternal == nil {
		return nil, invalidPolicy()
	}
	return changePolicy(c.Request.Context(), tx, u, accountPolicy{Registration: req.Registration, Version: req.Version, AllowTeams: *req.AllowTeams, DefaultCanCreate: *req.DefaultCanCreate, AllowExternal: *req.AllowExternal})
}
