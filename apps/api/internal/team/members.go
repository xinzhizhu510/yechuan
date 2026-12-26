package team

import (
	"context"

	"gorm.io/gorm"

	"yechuan/internal/core"
)

func members(ctx context.Context, tx *gorm.DB, u core.User, bookID string, q listQuery) (pageResponse[member], error) {
	role, _, err := Access(ctx, tx, u.ID, bookID, false)
	if err != nil {
		return pageResponse[member]{}, err
	}
	if role != "owner" && role != "admin" {
		return pageResponse[member]{}, forbidden()
	}
	return queryMembers(ctx, tx, bookID, q)
}

func checkMember(actor, current, next string) error {
	if actor != "owner" && actor != "admin" {
		return forbidden()
	}
	if current == "owner" || actor == "admin" && (current == "admin" || next == "admin") {
		return forbidden()
	}
	switch next {
	case "admin", "editor", "reader":
		return nil
	case "remove":
		if current == "" {
			return core.Error(404, "member_not_found", "成员已不存在")
		}
		return nil
	default:
		return core.Error(400, "invalid_role", "请选择有效的文集角色")
	}
}

func changeMember(ctx context.Context, tx *gorm.DB, u core.User, bookID string, in memberRequest) error {
	b, err := findBook(ctx, tx, u.ID, bookID, true)
	if err != nil {
		return err
	}
	if b.Deleted {
		return bookMissing()
	}
	if b.Role != "owner" && b.Role != "admin" {
		return forbidden()
	}
	if b.Archived {
		return archived()
	}
	if b.Version != in.Version {
		return conflict()
	}
	if b.Visibility == "private" {
		return core.Error(409, "private_book", "请先将可见范围改为指定成员或全员可读")
	}
	target, err := teamRecipient(ctx, tx, u.ID, in.Name)
	if err != nil {
		return err
	}

	current, err := memberRole(ctx, tx, b.ID, target)
	if err != nil {
		return err
	}
	if err = checkMember(b.Role, current, in.Role); err != nil {
		return err
	}
	// 分页添加不能把未显示的老成员当作新人，覆盖其已有角色。
	if in.ExpectNew && current != "" {
		return core.Error(409, "member_exists", "该成员已存在，请搜索账号后编辑角色")
	}
	if in.Role == "remove" {
		err = removeMember(ctx, tx, b.ID, target)
	} else {
		err = putMember(ctx, tx, b.ID, target, in.Role)
	}
	if err != nil {
		return err
	}
	return recordChange(ctx, tx, u.ID, b.ID, "member."+in.Role, target)
}

func transfer(ctx context.Context, tx *gorm.DB, b book, oldOwner, newOwner string) error {
	if oldOwner == newOwner {
		return core.Error(400, "same_owner", "请选择另一位成员作为新所有者")
	}
	if err := replaceOwner(ctx, tx, b.ID, newOwner); err != nil {
		return err
	}
	if err := removeMember(ctx, tx, b.ID, newOwner); err != nil {
		return err
	}
	if b.Visibility == "private" {
		return nil
	}
	return putMember(ctx, tx, b.ID, oldOwner, "admin")
}
