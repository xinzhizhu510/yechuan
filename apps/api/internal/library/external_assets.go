package library

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"yechuan/internal/core"
)

var externalAttachment = regexp.MustCompile(`\]\(attachment:([0-9]+)\)`)

type ExternalAsset struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Image bool   `json:"image"`
	Added bool   `json:"added"`
}

// 按两版 Markdown 的真实引用核对。仅限已授权文档的本人确认页调用。
func (b *ExternalBook) AssetChanges(ctx context.Context, before, after string) ([]ExternalAsset, error) {
	from, err := assetIDs(before, b.s.repo.book)
	if err != nil {
		return nil, err
	}
	to, err := assetIDs(after, b.s.repo.book)
	if err != nil {
		return nil, err
	}
	changed := make(map[string]bool, len(from)+len(to))
	for _, id := range from {
		changed[id] = false
	}
	for _, id := range to {
		if _, existed := changed[id]; existed {
			delete(changed, id)
		} else {
			changed[id] = true
		}
	}
	if len(changed) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(changed))
	for id := range changed {
		ids = append(ids, id)
	}
	items, err := b.s.repo.externalAssetLabels(ctx, ids, b.s.editor())
	for i := range items {
		items[i].Added = changed[items[i].ID]
	}
	return items, err
}

func (b *ExternalBook) ChangedImage(ctx context.Context, id, before, after string) (core.File, error) {
	files, err := b.AssetChanges(ctx, before, after)
	if err != nil {
		return core.File{}, err
	}
	if !slices.ContainsFunc(files, func(f ExternalAsset) bool { return f.ID == id && f.Image }) {
		return core.File{}, missing()
	}
	return b.s.download(ctx, id)
}

// 外部写入只能沿用当前稿件的附件或绑定本次暂存文件，不能靠同一文集中的
// 其他文档地址绕过更窄的目录授权。代码块里的示例链接不算一次上传。
func externalReferences(book, original, body string, count int) (string, []string, error) {
	allowed, err := assetIDs(original, book)
	if err != nil {
		return "", nil, err
	}
	ids := make([]string, count)
	for i := range ids {
		ids[i] = core.ID()
	}
	missingRef := false
	// 纯追加时只展开新增段落的占位符，不改写原稿中的示例。
	prefix := ""
	if strings.HasPrefix(body, original) {
		prefix, body = original, body[len(original):]
	}
	body = externalAttachment.ReplaceAllStringFunc(body, func(v string) string {
		n, err := strconv.Atoi(v[len("](attachment:") : len(v)-1])
		if err != nil || n < 1 || n > len(ids) {
			missingRef = true
			return v
		}
		return "](/api/books/" + book + "/assets/" + ids[n-1] + ")"
	})
	body = prefix + body
	if missingRef {
		return "", nil, invalid("附件序号与上传列表不一致")
	}
	current, err := assetIDs(body, book)
	if err != nil {
		return "", nil, err
	}
	known := make(map[string]bool, len(allowed)+len(ids))
	for _, id := range allowed {
		known[id] = true
	}
	for _, id := range ids {
		known[id] = true
	}
	for _, id := range current {
		if !known[id] {
			return "", nil, invalid("请上传新附件或保留当前文档的附件")
		}
	}
	for _, id := range ids {
		if !slices.Contains(current, id) {
			return "", nil, invalid("请在正文中引用每个上传的附件")
		}
	}
	return body, ids, nil
}

func (b *ExternalBook) attach(ctx context.Context, nodeID string, ids []string, files []core.File) error {
	for i, file := range files {
		if err := b.s.repo.insertAsset(ctx, ids[i], nodeID, file); err != nil {
			return err
		}
		if err := b.s.repo.audit(ctx, "asset.upload", ids[i]); err != nil {
			return err
		}
	}
	return nil
}
