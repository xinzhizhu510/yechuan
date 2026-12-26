package transfer

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"yechuan/internal/core"
	"yechuan/internal/library"
)

type plan struct {
	report      report
	nodes       []library.ImportNode
	assets      []library.ImportAsset
	docs, mrIDs map[string]string
	resources   map[string]string
	files       map[string][]byte
	seen        map[string]bool
	count       int
}

func buildPlan(ctx context.Context, a *archive, filename, digest, book string) (*plan, error) {
	p := &plan{
		report: report{BookID: book, Name: a.Name, Description: strings.TrimSpace(a.Description), Format: a.Format, Filename: filename, Digest: digest, Issues: a.Issues},
		docs:   map[string]string{}, mrIDs: map[string]string{}, resources: map[string]string{}, files: a.Files, seen: map[string]bool{},
	}
	// 预分配标识，使在目录中指向后续文章的旧站链接也能准确改写。
	for _, e := range a.Entries {
		id := core.ID()
		item := reportItem{ID: id, Path: e.Path, Title: e.Title, Kind: e.Kind, Parent: e.Parent}
		n := library.ImportNode{ID: id, Title: e.Title, Kind: e.Kind, Body: e.Body}
		if e.Parent >= 0 {
			n.ParentID = p.nodes[e.Parent].ID
		}
		if e.Kind == "doc" {
			p.report.Documents++
			p.docs[e.Path] = id
			if e.SourceID != "" {
				p.mrIDs[e.SourceID] = id
			}
		} else {
			p.report.Folders++
		}
		p.nodes = append(p.nodes, n)
		p.report.Items = append(p.report.Items, item)
	}
	for i, e := range a.Entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if e.Kind != "doc" {
			continue
		}
		node := &p.nodes[i]
		resolve := func(target string, image bool) string { return p.resolve(e.Path, node.ID, target, image) }
		body := e.Body
		if a.Format == "mrdoc" {
			body = convertImages(body)
		}
		node.Body = rewriteLinks(body, resolve)
		if p.count > maxTransferLinks {
			return nil, archiveLimit("文集链接数超过 50000，请拆分后导入")
		}
		if len(node.Body) > 1<<20 {
			return nil, archiveLimit("转换链接后的单篇正文超过 1 MiB，请拆分后导入")
		}
	}
	skipped := map[string]bool{}
	for _, note := range a.Issues {
		if note.Code == "unsupported_document" {
			skipped[note.Path] = true
		}
	}
	var unused []string
	for name := range a.Files {
		if p.docs[name] != "" || p.resources[name] != "" || isManifest(name) || skipped[name] {
			continue
		}
		unused = append(unused, name)
	}
	sort.Strings(unused)
	for _, name := range unused {
		p.warn("unused_file", name, "未作为正文或有效附件导入，文件保留在原包中")
	}
	p.report.Assets = len(p.assets)
	return p, nil
}
func isManifest(file string) bool {
	switch strings.ToLower(file) {
	case "mrdoc.yaml", "mrdoc.yml", "yechuan.json":
		return true
	}
	return false
}
func (p *plan) warn(code, file, detail string) {
	if len(p.report.Issues) > 4000 {
		return
	}
	if len(p.report.Issues) == 4000 {
		p.report.Issues = append(p.report.Issues, issue{"more_issues", "", "仅列出前 4000 个问题，请分包检查"})
		return
	}
	detail = truncate(detail, 320)
	key := code + "\x00" + file + "\x00" + detail
	if !p.seen[key] {
		p.seen[key] = true
		p.report.Issues = append(p.report.Issues, issue{code, file, detail})
	}
}

var mrDocLink = regexp.MustCompile(`^/?(?:project/[0-9]+/)?doc/([0-9]+)/?$`)
var escapePunctuation = regexp.MustCompile(`\\([()\[\]<>#% _\\])`)

func (p *plan) resolve(file, nodeID, target string, image bool) string {
	p.count++
	if p.count > maxTransferLinks {
		return target
	}
	if strings.HasPrefix(target, "#book/") || strings.HasPrefix(target, "#share/") {
		p.warn("workspace_link", file, "无法验证原站工作区链接，已取消跳转")
		return "#"
	}
	if strings.HasPrefix(target, "#") {
		return target
	}
	// 拆分后只对路径解码一次，不让编码过的 #、? 变成片段、查询或网络请求。
	raw := html.UnescapeString(escapePunctuation.ReplaceAllString(target, "$1"))
	u, err := url.Parse(raw)
	if err != nil || !utf8.ValidString(u.Path) || strings.IndexFunc(u.Path, unsafeRune) >= 0 {
		p.warn("invalid_link", file, "地址格式不受支持，请核对原文")
		return "#"
	}
	if u.IsAbs() || u.Host != "" || strings.HasPrefix(raw, "//") {
		if image {
			p.warn("external_image", file, "外部图片未下载，页川仅显示替代文字")
		}
		return target
	}
	if u.Path == "" {
		return target
	}
	if strings.HasPrefix(path.Clean(u.Path), "/api/") {
		p.warn("workspace_link", file, "原站接口链接不能直接使用，已取消跳转")
		return "#"
	}
	var id string
	if m := mrDocLink.FindStringSubmatch(u.Path); m != nil && p.report.Format == "mrdoc" {
		id = p.mrIDs[m[1]]
		if id == "" {
			p.warn("missing_document_link", file, "未找到原站文档 "+m[1]+"，已取消跳转")
			return "#"
		}
	}
	local := path.Join(path.Dir(file), u.Path)
	if strings.HasPrefix(u.Path, "/") {
		local = path.Clean(strings.TrimLeft(u.Path, "/"))
	}
	if _, ok := p.files[local]; !ok && strings.HasPrefix(strings.TrimPrefix(u.Path, "./"), "media/") {
		local = path.Clean(strings.TrimPrefix(u.Path, "./"))
	}
	if id == "" {
		id = p.docs[local]
	}
	if id != "" {
		if image {
			p.warn("invalid_image", file, "图片位置引用了文档，已保留替代文字")
			return "#"
		}
		if u.Fragment != "" {
			p.warn("section_link", file, "文内章节定位需要核对，已链接至目标文档")
		}
		return "#book/" + p.report.BookID + "/" + id
	}
	data, ok := p.files[local]
	if !ok || isManifest(local) || strings.HasPrefix(local, "../") {
		p.warn("missing_resource", file, "包内未找到引用文件 "+truncate(u.Path, 180)+"，已取消跳转")
		return "#"
	}
	if cached, ok := p.resources[local]; ok {
		return cached
	}
	content, err := library.ValidateFile(path.Base(local), data)
	if err != nil {
		p.warn("unsupported_resource", file, fmt.Sprintf("文件 %s 未导入，%s", truncate(local, 180), err))
		p.resources[local] = "#"
		return "#"
	}
	assetID := core.ID()
	p.assets = append(p.assets, library.ImportAsset{ID: assetID, NodeID: nodeID, File: content})
	if image && !strings.HasPrefix(content.MediaType, "image/") {
		p.warn("image_format", file, "图片 "+truncate(local, 180)+" 已保存，无法内联预览")
	}
	p.resources[local] = "/api/books/" + p.report.BookID + "/assets/" + assetID
	return p.resources[local]
}
