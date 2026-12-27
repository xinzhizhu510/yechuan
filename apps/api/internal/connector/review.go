package connector

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"gorm.io/gorm"

	"yechuan/internal/core"
	"yechuan/internal/library"
	"yechuan/internal/team"
)

type draft struct {
	OriginalPublished int    `json:"originalPublished"`
	BeforeTitle       string `json:"beforeTitle"`
	BeforeBody        string `json:"beforeBody"`
	Title             string `json:"title"`
	Body              string `json:"body"`
}
type reviewView struct {
	Event         event                   `json:"event"`
	Path          string                  `json:"path"`
	Team          bool                    `json:"team"`
	Published     int                     `json:"published"`
	LatestVersion int                     `json:"latestVersion,omitempty"`
	Assets        []library.ExternalAsset `json:"assets,omitempty"`
	changes
	draft
}

func review(ctx context.Context, tx *gorm.DB, u core.User, id, decision, imageID string) (any, error) {
	if !core.ValidID(id) {
		return nil, expired()
	}
	e, err := findEvent(ctx, tx, event{ID: id, UID: u.ID}, false)
	if err != nil {
		return nil, err
	}
	if e.ID == "" || (e.Tool != "prepare_update" && e.Tool != "prepare_publish") {
		return nil, expired()
	}
	if e.State != waiting {
		// 再次打开同一账号处理过的链接只能看到结果，不返回提案、标题或目标标识。
		if decision == "" && imageID == "" {
			return map[string]any{"outcome": e.State, "version": e.Version}, nil
		}
		return nil, expired()
	}
	ctx = core.WithSpace(ctx, e.SpaceID)
	write := decision != ""
	// 锁顺序与授权调整保持一致，避免另一个窗口撤销授权时仍执行旧提案。
	load := ReadGrant
	if write {
		load = LoadGrant
	}
	c, err := load(ctx, tx, u.ID, e.GrantID)
	if err != nil {
		return nil, err
	}
	if c.Version != e.GrantVersion {
		return nil, expired()
	}
	if write {
		e, err = findEvent(ctx, tx, event{ID: id, UID: u.ID}, true)
		if err != nil {
			return nil, err
		}
		if e.State != waiting {
			return nil, expired()
		}
		if decision == "reject" {
			e.State = "rejected"
			return finishReview(ctx, tx, e)
		}
	}
	c.Permissions, err = Effective(ctx, tx, u, c, e.SpaceID, e.BookID)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(c.Permissions, e.Action) {
		return nil, grantDenied()
	}
	payload, err := getStage(ctx, tx, e, id, "proposal")
	if err != nil {
		return nil, err
	}
	v := reviewView{Event: e, Team: e.SpaceID != u.ID}
	if err = json.Unmarshal(payload, &v.draft); err != nil {
		return nil, err
	}
	in := Request{SpaceID: e.SpaceID, BookID: e.BookID, ParentID: e.ParentID, NodeID: e.NodeID, Version: e.Version, Title: v.Title, Body: v.Body}
	if !write {
		// 此处仅供登录后的本人核对。版本冲突时允许比较最新草稿，原提案仍绑定旧版本。
		book, err := library.OpenExternal(ctx, tx, u.ID, e.BookID, documentRoots(c, in), false, true)
		if err != nil {
			return nil, err
		}
		checked, err := readDocument(ctx, book, e.NodeID, 0)
		if err != nil {
			return nil, err
		}
		if checked.Version != e.Version && e.Action == "update" {
			v.LatestVersion = checked.Version
			v.BeforeTitle, v.BeforeBody = checked.Title, checked.Body
		} else if checked.Version != e.Version || checked.Published != v.OriginalPublished {
			return nil, changedVersion()
		}
		for _, n := range book.Tree() {
			if n.ID == e.NodeID && n.ParentID != e.ParentID {
				return nil, changedVersion()
			}
		}
		v.Published = checked.Published
		if imageID != "" {
			return book.ChangedImage(ctx, imageID, v.BeforeBody, v.Body)
		}
		v.Assets, err = book.AssetChanges(ctx, v.BeforeBody, v.Body)
		if err != nil {
			return nil, err
		}
		for i := range v.Assets {
			v.Assets[i].Name = safeLabel(v.Assets[i].Name)
		}
		locs, err := Locations(ctx, tx, u)
		if err != nil {
			return nil, err
		}
		for _, loc := range locs {
			if loc.BookID == e.BookID && loc.SpaceID == e.SpaceID {
				if v.Path == "" {
					v.Path = loc.SpaceName + " / " + loc.BookName
				}
				if loc.ParentID == e.ParentID && e.ParentID != "" {
					v.Path += " / " + strings.Trim(loc.Path, " /")
					break
				}
			}
		}
	} else {
		fresh, err := RunDocument(ctx, tx, u, c, e.Tool, in, nil, false)
		if err != nil {
			return nil, err
		}
		if fresh.Action != e.Action || fresh.Version != e.Version || fresh.Title != v.Title || fresh.Body != v.Body || fresh.Published != v.OriginalPublished || fresh.Data != e.ParentID {
			return nil, changedVersion()
		}
	}
	if e.Tool == "prepare_publish" {
		v.changes, err = shareImpact(ctx, tx, e)
		if err != nil {
			return nil, err
		}
		if v.digest != e.Impact {
			return nil, core.Error(409, "audience_changed", "分享范围已改变，请重新发起确认")
		}
	}
	if !write {
		return v, nil
	}
	result, err := RunDocument(ctx, tx, u, c, e.Tool, in, nil, true)
	if err != nil {
		return nil, err
	}
	if result.Action != e.Action || result.State == waiting {
		return nil, changedVersion()
	}
	if err := team.CheckQuota(ctx, tx, u.ID); err != nil {
		return nil, err
	}
	e.State, e.Version = result.State, result.Version
	return finishReview(ctx, tx, e)
}
func changedVersion() error {
	return core.Error(409, "version_conflict", "文档版本或审核策略已改变，本次未保存，请对比最新草稿并重新发起")
}
func finishReview(ctx context.Context, tx *gorm.DB, e event) (event, error) {
	if err := completeEvent(ctx, tx, e); err != nil {
		return e, err
	}
	return e, core.Audit(ctx, tx, e.UID, "connector."+e.State, e.BookID, e.ID)
}
