package assist

import (
	"context"
	"errors"
	"slices"

	"gorm.io/gorm"

	"yechuan/internal/aiadmin"
	"yechuan/internal/core"
	"yechuan/internal/team"
)

type document struct {
	Title       string `gorm:"column:title"`
	Body        string `gorm:"column:body"`
	Version     int    `gorm:"column:version"`
	BookVersion int    `gorm:"column:book_version"`
}

// 当前版本由服务端按发布指针或草稿指针解析。即使知道历史版号也不能绕过可见范围。
func readDocument(ctx context.Context, tx *gorm.DB, uid, book, node string, published bool) (document, error) {
	var d document
	scope := team.SearchableBooks(ctx, tx, uid, book).Where("b.archived = 0")
	query := tx.WithContext(ctx).Table("(?) AS allowed", scope).
		Joins("JOIN nodes n ON n.book_id=allowed.id AND n.id=? AND n.kind='doc' AND n.trash_root=''", node).
		Select("allowed.version AS book_version,v.version,v.title,v.body")
	if published {
		query = query.Joins("JOIN node_versions v ON v.node_id=n.id AND v.version=n.published AND n.published>0 AND n.withdrawn=0")
	} else {
		query = query.Joins("JOIN node_versions v ON v.node_id=n.id AND v.version=n.version AND allowed.can_edit=1")
	}
	err := query.Take(&d).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return d, core.Error(404, "node_not_found", "文档或所选来源已无权访问")
	}
	return d, err
}

// 跨文集复用材料前，目标文集的所有潜在读者都必须拥有来源版本的相应权限。
// 团队公开文集还会增加未来读者。跟随最新版本的外链也会扩大范围。
func checkAudience(ctx context.Context, tx *gorm.DB, t target, ref reference) error {
	if t.book == ref.Book {
		return nil
	}
	var allowed bool
	err := tx.WithContext(ctx).Raw(`SELECT
 NOT EXISTS(SELECT 1 FROM share_links l WHERE l.book_id=d.id AND l.node_id IN ('',?)
  AND l.revoked=0 AND l.fixed=0 AND (l.expires_at IS NULL OR l.expires_at>UTC_TIMESTAMP(6))
  AND (l.max_visits=0 OR l.visits<l.max_visits))
 AND ((s.visibility='team' AND ?) OR
 (d.visibility<>'team' AND
 NOT EXISTS(SELECT 1 FROM (
  SELECT owner_id uid FROM books WHERE id=?
  UNION SELECT user_id uid FROM book_members WHERE book_id=?
 ) audience
 LEFT JOIN book_members m ON m.book_id=? AND m.user_id=audience.uid
 WHERE audience.uid<>s.owner_id
 AND (s.visibility='private' OR m.user_id IS NULL OR (m.member_role='reader' AND ?)))))
 FROM books d JOIN books s ON s.space_id=d.space_id AND s.id=?
 WHERE d.id=? AND d.space_id=?`, t.node, ref.Source == "published", t.book, t.book, ref.Book, ref.Source == "draft", ref.Book, t.book, core.SpaceID(ctx, t.uid)).Scan(&allowed).Error
	if err != nil {
		return err
	}
	if !allowed {
		return core.Error(403, "ai_reference_audience", "目标文集可能扩大材料的可见范围，请移除此引用")
	}
	return nil
}

func editor(role string) bool { return role == "owner" || role == "admin" || role == "editor" }

type target struct {
	uid, book, node string
	session         []byte
}

func (t target) load(ctx context.Context, tx *gorm.DB, in input, write bool) (document, []document, error) {
	books := []string{t.book}
	seen := map[string]bool{t.node: true}
	for _, ref := range in.References {
		if !core.ValidID(ref.Book) || !core.ValidID(ref.Node) || ref.Version < 1 ||
			(ref.Source != "published" && ref.Source != "draft") || seen[ref.Node] {
			return document{}, nil, invalid("请选择不重复、带版本的已发布文档或最新草稿")
		}
		seen[ref.Node] = true
		books = append(books, ref.Book)
	}
	// 不同目标相互引用时也按同样的顺序获取各文集锁。
	slices.Sort(books)
	roles := map[string]string{}
	for _, id := range slices.Compact(books) {
		role, _, err := team.Access(ctx, tx, t.uid, id, write)
		if err != nil {
			return document{}, nil, err
		}
		roles[id] = role
	}
	if !editor(roles[t.book]) {
		return document{}, nil, core.Error(403, "ai_forbidden", "仅文档编辑者可使用写作助手")
	}
	doc, err := readDocument(ctx, tx, t.uid, t.book, t.node, false)
	if err != nil {
		return doc, nil, err
	}
	if in.Version != 0 && doc.Version != in.Version {
		return doc, nil, core.Error(409, "version_conflict", "文档已有新版本，请对照最新内容")
	}
	var refs []document
	for _, ref := range in.References {
		if ref.Source == "draft" && !editor(roles[ref.Book]) {
			return doc, nil, core.Error(403, "ai_reference_denied", "没有来源草稿的编辑权限")
		}
		if err := aiadmin.AllowReference(ctx, tx, t.uid, ref.Book); err != nil {
			return doc, nil, err
		}
		if err := checkAudience(ctx, tx, t, ref); err != nil {
			return doc, nil, err
		}
		d, err := readDocument(ctx, tx, t.uid, ref.Book, ref.Node, ref.Source == "published")
		if err != nil {
			return doc, nil, err
		}
		if d.Version != ref.Version {
			return doc, nil, core.Error(409, "ai_reference_changed", "引用文档已更新，请重新选择")
		}
		refs = append(refs, d)
	}
	return doc, refs, nil
}
