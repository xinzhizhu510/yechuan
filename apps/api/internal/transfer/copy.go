package transfer

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"yechuan/internal/core"
	"yechuan/internal/library"
	"yechuan/internal/team"
)

type copyRequest struct {
	TargetSpaceID string `json:"targetSpaceId"`
	Name          string `json:"name"`
	Mode          string `json:"mode"`
	Token         string `json:"token"`
}
type copyPreview struct {
	Token        string `json:"token"`
	Documents    int    `json:"documents"`
	Attachments  int    `json:"attachments"`
	Bytes        int64  `json:"bytes"`
	MissingLinks int    `json:"missingLinks"`
}

type copyResult struct {
	ID string `json:"id"`
}

func (key previewKey) copyToTeam(ctx context.Context, tx *gorm.DB, u core.User, source string, in copyRequest) (any, error) {
	if core.SpaceID(ctx, u.ID) != u.ID || !core.ValidID(in.TargetSpaceID) || in.TargetSpaceID == u.ID {
		return nil, core.Error(403, "copy_direction", "仅支持从个人空间复制到团队")
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 120 || strings.IndexFunc(in.Name, unsafeRune) >= 0 || (in.Mode != "latest" && in.Mode != "published") {
		return nil, core.Error(400, "copy_invalid", "请确认文集名称和版本范围")
	}
	target := core.WithSpace(ctx, in.TargetSpaceID)
	if err := team.RequireCreate(target, tx, u.ID, true); err != nil {
		return nil, err
	}
	r := exportRepository{tx: tx, book: source, latest: in.Mode == "latest"}
	if err := r.lockPersonal(ctx, u.ID); err != nil {
		return nil, err
	}
	meta, err := r.metadata(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	nodes, err := r.nodes(ctx)
	if err != nil {
		return nil, err
	}
	p, err := planExport(ctx, meta, nodes, r.parents)
	if err != nil {
		return nil, err
	}
	assets, err := r.assets(ctx, maxArchiveFiles-1-len(p.docs))
	if err != nil {
		return nil, err
	}
	if err = p.addMedia(assets); err != nil {
		return nil, err
	}
	// 确认凭据绑定来源内容版本、目录、目标团队和复制方式，不信任客户端提交的清单或用量。
	raw, err := json.Marshal([]any{source, in.TargetSpaceID, in.Name, in.Mode, meta, nodes, assets})
	if err != nil {
		return nil, err
	}
	hash := digest(raw)
	book := core.ID()
	const purpose = "personal-book-copy"
	if in.Token != "" {
		book, err = key.verify("copy/"+u.ID, purpose, hash, in.Token, time.Now())
		if err != nil {
			return nil, core.Error(409, "copy_changed", "来源或复制选项已变化，或预览已过期，请重新预览")
		}
		if err = r.checkCopyID(ctx, book); err != nil {
			return nil, err
		}
	}
	copy := p.newDraftCopy(source, book, assets)
	if err = r.stream(ctx, false, copy.addBody); err != nil {
		return nil, err
	}
	if in.Token == "" {
		// 用重建后的实际正文和标题计费，失效链接缩短后的大小与空间用量一致。
		var size int64
		for _, node := range copy.nodes {
			size += int64(len(node.Title) + len(node.Body))
		}
		for _, asset := range assets {
			size += asset.Size
		}
		return copyPreview{Token: key.sign("copy/"+u.ID, purpose, hash, book, time.Now()), Documents: len(p.docs), Attachments: len(assets), Bytes: size, MissingLinks: copy.missing}, nil
	}
	if err = r.stream(ctx, true, copy.addFile); err != nil {
		return nil, err
	}
	if len(copy.files) != len(assets) {
		return nil, exportInconsistent()
	}
	if _, err = team.CreateImported(target, tx, u, book, in.Name, meta.Description); err != nil {
		return nil, err
	}
	if err = library.ImportDrafts(target, tx, u, book, copy.nodes, copy.files); err != nil {
		return nil, err
	}
	if err = team.CheckQuota(target, tx, u.ID); err != nil {
		return nil, err
	}
	// 分别记账，团队侧审计不写入个人空间的文集标识。
	if err = core.Audit(ctx, tx, u.ID, "book.copy_out", source, in.TargetSpaceID); err != nil {
		return nil, err
	}
	return copyResult{ID: book}, core.Audit(target, tx, u.ID, "book.copy_in", book, "")
}

type draftCopy struct {
	nodes   []library.ImportNode
	files   []library.ImportAsset
	docs    map[string]int
	links   map[string]string
	assets  map[string]library.ImportAsset
	missing int
}

func (p *exportPlan) newDraftCopy(source, target string, assets []exportAsset) *draftCopy {
	c := &draftCopy{docs: map[string]int{}, links: map[string]string{}, assets: map[string]library.ImportAsset{}}
	byPath := map[string]string{}
	for id, path := range p.docs {
		byPath[path] = id
	}
	for i, item := range p.manifest.Items {
		n := library.ImportNode{ID: core.ID(), Title: item.Title, Kind: item.Kind}
		if item.Parent >= 0 {
			n.ParentID = c.nodes[item.Parent].ID
		}
		c.nodes = append(c.nodes, n)
		if item.Kind == "doc" {
			id := byPath[item.Path]
			c.docs[id] = i
			c.links["#book/"+source+"/"+id] = "#book/" + target + "/" + n.ID
		}
	}
	for _, a := range assets {
		id := core.ID()
		c.assets[a.ID] = library.ImportAsset{ID: id, File: core.File{Name: a.Name}}
		c.links["/api/books/"+source+"/assets/"+a.ID] = "/api/books/" + target + "/assets/" + id
	}
	return c
}

func (c *draftCopy) addBody(id string, data []byte) error {
	i, ok := c.docs[id]
	if !ok {
		return exportInconsistent()
	}
	n := &c.nodes[i]
	n.Body = rewriteLinks(string(data), func(dst string, _ bool) string {
		if mapped, ok := c.links[dst]; ok {
			if strings.HasPrefix(dst, "/api/books/") {
				_, asset, _ := strings.Cut(dst, "/assets/")
				a := c.assets[asset]
				if a.NodeID == "" {
					a.NodeID = n.ID
					c.assets[asset] = a
				}
			}
			return mapped
		}
		if strings.HasPrefix(dst, "#book/") || strings.HasPrefix(dst, "#share/") || strings.HasPrefix(dst, "/api/books/") || strings.Contains(dst, "?space=") && strings.Contains(dst, "#book/") {
			c.missing++
			return "#"
		}
		return dst
	})
	return nil
}

func (c *draftCopy) addFile(id string, data []byte) error {
	a := c.assets[id]
	if a.NodeID == "" {
		return exportInconsistent()
	}
	file, err := library.ValidateFile(a.File.Name, data)
	if err != nil {
		return err
	}
	a.File = file
	c.files = append(c.files, a)
	return nil
}
