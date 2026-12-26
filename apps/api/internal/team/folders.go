package team

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	"yechuan/internal/core"
)

const folderLimit = 30

func folderMissing() error {
	return core.Error(404, "folder_not_found", "智能文件夹不存在或已无权访问")
}

func folderNameTaken() error {
	return core.Error(409, "folder_name_taken", "已有同名智能文件夹，请换一个名称")
}

// 保留查询中的指令、引号和技术符号，实际执行时再由搜索接口解释条件。
func (in *folderFields) validate() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Text = strings.TrimSpace(in.Text)
	switch {
	case !validName(in.Name, 64):
		return core.Error(400, "invalid_folder_name", "智能文件夹名称需为 1 到 64 个字符")
	case !validName(in.Text, 256):
		return core.Error(400, "invalid_folder_query", "搜索条件需为 1 到 256 个字符")
	case in.BookID != "" && !core.ValidID(in.BookID):
		return core.Error(400, "invalid_folder_book", "请选择有效的文集")
	}
	return nil
}

func visibleFolders(ctx context.Context, tx *gorm.DB, uid string) ([]folderView, error) {
	if _, err := currentSpace(ctx, tx, uid, false); err != nil {
		return nil, err
	}
	return queryFolders(ctx, tx, uid)
}

func authorizeFolderBook(ctx context.Context, tx *gorm.DB, uid, bookID string) error {
	if bookID == "" {
		return nil
	}
	err := lockSearchableBook(ctx, tx, uid, bookID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return bookMissing()
	}
	return err
}

func insertFolder(ctx context.Context, tx *gorm.DB, uid string, in folderFields) (string, error) {
	if _, err := currentSpace(ctx, tx, uid, true); err != nil {
		return "", err
	}
	if err := in.validate(); err != nil {
		return "", err
	}
	if err := authorizeFolderBook(ctx, tx, uid, in.BookID); err != nil {
		return "", err
	}
	id := core.ID()
	// 会话校验已经持有账号共享锁。使用按账号唯一的槽位限制配额，避免并发升级账号锁。
	// 另一请求占用了选中的槽位时，读已提交的最新列表，重新选择空位。
	for range folderLimit {
		used, err := folderSlots(ctx, tx, uid, in.Name)
		if err != nil {
			return "", err
		}
		slot := 1
		for _, item := range used {
			if item.NameTaken {
				return "", folderNameTaken()
			}
			if slot == item.Slot {
				slot++
			}
		}
		if slot > folderLimit {
			break
		}
		err = storeFolder(ctx, tx, uid, id, slot, in)
		if duplicate(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		return id, core.Audit(ctx, tx, uid, "search_folder.create", in.BookID, id)
	}
	return "", core.Error(409, "folder_limit", "每个账号在当前空间最多创建 30 个智能文件夹")
}

func updateFolder(ctx context.Context, tx *gorm.DB, uid, id string, in folderChange) error {
	if _, err := currentSpace(ctx, tx, uid, true); err != nil {
		return err
	}
	if !core.ValidID(id) {
		return folderMissing()
	}
	if in.Action != "update" && in.Action != "delete" {
		return core.Error(400, "invalid_action", "未知的智能文件夹操作")
	}
	if in.Version < 1 {
		return core.Error(400, "invalid_folder_version", "请指定智能文件夹版本")
	}
	current, err := lockFolder(ctx, tx, uid, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return folderMissing()
	}
	if err != nil {
		return err
	}
	// 修改范围前先确认仍可访问原文集，防止通过把 bookId 改为空绕过撤权。
	bookID := ""
	if current.BookID != nil {
		bookID = *current.BookID
		if err = authorizeFolderBook(ctx, tx, uid, bookID); err != nil {
			return err
		}
	}
	if in.Version != current.Version {
		return core.Error(409, "folder_conflict", "智能文件夹已变更，请刷新后再试")
	}
	if in.Action == "delete" {
		err = deleteFolder(ctx, tx, uid, id)
	} else {
		if err = in.validate(); err != nil {
			return err
		}
		if in.BookID != bookID {
			bookID = in.BookID
			if err = authorizeFolderBook(ctx, tx, uid, bookID); err != nil {
				return err
			}
		}
		err = setFolderFields(ctx, tx, uid, id, in.folderFields)
		if duplicate(err) {
			return folderNameTaken()
		}
	}
	if err != nil {
		return err
	}
	return core.Audit(ctx, tx, uid, "search_folder."+in.Action, bookID, id)
}
