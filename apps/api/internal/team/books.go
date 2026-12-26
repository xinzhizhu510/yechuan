package team

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"

	"yechuan/internal/core"
)

func bookMissing() error { return core.Error(404, "book_not_found", "文集不存在或无权访问") }
func archived() error    { return core.Error(403, "archived", "文集已归档，请先取消归档") }
func conflict() error {
	return core.Error(409, "book_conflict", "文集已变更，请刷新后再试")
}

func visibleBooks(ctx context.Context, tx *gorm.DB, uid string) ([]book, error) {
	if _, err := currentSpace(ctx, tx, uid, false); err != nil {
		return nil, err
	}
	return queryBooks(ctx, tx, uid)
}

func findBook(ctx context.Context, tx *gorm.DB, uid, id string, lock bool) (book, error) {
	if lock {
		if _, err := currentSpace(ctx, tx, uid, true); err != nil {
			return book{}, err
		}
	}
	b, err := queryBook(ctx, tx, uid, id, lock)
	if lock && err == nil && core.SpaceID(ctx, uid) != uid {
		// 负责人已失权时，仍有阅读权的成员保留只读访问，交接另走团队管理流程。
		if err := checkBookOwner(ctx, tx, id); err != nil {
			return book{}, err
		}
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return b, bookMissing()
	}
	return b, err
}

// Access 在文档事务中读取当前有效角色。所有写操作与成员变更共用文集锁，
// 调用方还需按具体动作校验返回的角色。
func Access(ctx context.Context, tx *gorm.DB, userID, bookID string, write bool) (string, bool, error) {
	b, err := findBook(ctx, tx, userID, bookID, write)
	if err != nil {
		return "", false, err
	}
	if b.Deleted {
		return "", false, bookMissing()
	}
	if write && b.Archived {
		return "", false, archived()
	}
	return b.Role, b.Review, nil
}

func (b *bookFields) validate() error {
	b.Name = strings.TrimSpace(b.Name)
	b.Description = strings.TrimSpace(b.Description)
	if !validName(b.Name, 120) || utf8.RuneCountInString(b.Description) > 1000 {
		return core.Error(400, "invalid_book", "文集名称需为 1 到 120 个字符，简介最多 1000 字")
	}
	if b.Visibility != "private" && b.Visibility != "members" && b.Visibility != "team" {
		return core.Error(400, "invalid_visibility", "请选择文集可见范围")
	}
	return nil
}

func insertBook(ctx context.Context, tx *gorm.DB, u core.User, in bookFields) (string, error) {
	return insertWithID(ctx, tx, u, core.ID(), in)
}

func insertWithID(ctx context.Context, tx *gorm.DB, u core.User, id string, in bookFields) (string, error) {
	if err := RequireCreate(ctx, tx, u.ID, true); err != nil {
		return "", err
	}
	if err := validateScope(ctx, u.ID, in); err != nil {
		return "", err
	}
	if err := in.validate(); err != nil {
		return "", err
	}
	if err := storeBook(ctx, tx, id, u.ID, in); err != nil {
		return "", err
	}
	return id, core.Audit(ctx, tx, u.ID, "book.create", id, "")
}

func CreateExample(ctx context.Context, tx *gorm.DB, u core.User) (string, error) {
	return insertBook(ctx, tx, u, bookFields{Name: "前端开发", Visibility: "private"})
}

// CreateImported 永远不继承旧站的可见性、成员和权限。
func CreateImported(ctx context.Context, tx *gorm.DB, u core.User, id, name, description string) (string, error) {
	if !core.ValidID(id) {
		return "", bookMissing()
	}
	return insertWithID(ctx, tx, u, id, bookFields{Name: name, Description: description, Visibility: "private"})
}

func (b book) authorizeChange(in change) error {
	if in.Action == "preference" && !b.Deleted {
		return nil
	}
	if b.Role != "owner" {
		return forbidden()
	}
	if b.Version != in.Version {
		return conflict()
	}
	if b.Deleted && in.Action != "restore" {
		return bookMissing()
	}
	if b.Archived && in.Action != "unarchive" && in.Action != "delete" && in.Action != "restore" {
		return archived()
	}
	if in.Action == "restore" && !b.Deleted || in.Action == "unarchive" && !b.Archived {
		return conflict()
	}
	return nil
}

func updateBook(ctx context.Context, tx *gorm.DB, u core.User, id string, in change) error {
	b, err := findBook(ctx, tx, u.ID, id, true)
	if err != nil {
		return err
	}
	if err = b.authorizeChange(in); err != nil {
		return err
	}
	var target string
	switch in.Action {
	case "preference":
		return savePreference(ctx, tx, u.ID, b.ID, in.preference)
	case "update":
		if err = validateScope(ctx, u.ID, in.bookFields); err != nil {
			return err
		}
		if err = in.validate(); err != nil {
			return err
		}
		err = setBookFields(ctx, tx, b.ID, in.bookFields)
		if err == nil && in.Visibility == "private" && b.Visibility != "private" {
			// 切回私有后清除旧授权，防止再次切换可见范围时意外恢复。
			err = clearMembers(ctx, tx, b.ID)
			if err == nil {
				err = revokeAccountShares(ctx, tx, u.ID, "s.book_id=?", b.ID)
			}
		}
	case "archive", "unarchive":
		err = setArchived(ctx, tx, b.ID, in.Action == "archive")
	case "delete", "restore":
		err = setDeleted(ctx, tx, b.ID, in.Action == "delete")
	case "transfer":
		target, err = teamRecipient(ctx, tx, u.ID, in.Name)
		if err == nil {
			err = transfer(ctx, tx, b, u.ID, target)
		}
	default:
		return core.Error(400, "invalid_action", "未知的文集操作")
	}
	if err != nil {
		return err
	}
	return recordChange(ctx, tx, u.ID, b.ID, "book."+in.Action, target)
}

func recordChange(ctx context.Context, tx *gorm.DB, uid, id, action, target string) error {
	if err := incrementVersion(ctx, tx, id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return bookMissing()
		}
		return err
	}
	return core.Audit(ctx, tx, uid, action, id, target)
}

func savePreference(ctx context.Context, tx *gorm.DB, uid, id string, p preference) error {
	p.Group = strings.TrimSpace(p.Group)
	if (p.Group != "" && !validName(p.Group, 64)) || p.Position < 0 || p.Position > 2147483647 {
		return core.Error(400, "invalid_preference", "分组最多 64 字，排序需为非负整数")
	}

	if err := putPreference(ctx, tx, uid, id, p); err != nil {
		return err
	}
	return core.Audit(ctx, tx, uid, "book.preference", id, "")
}
