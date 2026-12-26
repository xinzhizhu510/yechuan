package library

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"yechuan/internal/core"
	"yechuan/internal/storage"
)

func (r repository) insertAsset(ctx context.Context, id, nodeID string, file core.File) error {
	remote, err := storage.Stage(ctx, r.tx, storage.Asset, id, file.Data)
	if err != nil {
		return err
	}
	if remote {
		// 原表不允许 NULL。合法附件非空，零字节用于指示内容已放入 COS。
		file.Data = []byte{}
	}
	return checkAffected(r.tx.WithContext(ctx).Create(&assetRecord{
		ID: id, NodeID: nodeID, AuthorID: r.uid, Name: file.Name, MediaType: file.MediaType, Content: file.Data,
	}))
}

// 归属文集与实际引用文集均需匹配。上传者可在首次保存前预览，其他编辑者可读
// 未删除文档的历史引用。阅读者必须命中当前发布指针，副本与原件的授权互相独立。
func (r repository) visibleAssets(ctx context.Context, editor bool) *gorm.DB {
	return r.tx.WithContext(ctx).Table("assets AS a").
		Joins("JOIN nodes AS src ON src.id = a.node_id").
		Where("src.book_id = ?", r.book).
		Where(`((? AND src.trash_root = '' AND a.author_id = ?) OR EXISTS (
			SELECT 1 FROM version_assets AS va JOIN nodes AS n ON n.id = va.node_id
			WHERE va.asset_id = a.id AND n.book_id = src.book_id AND n.trash_root = ''
			AND (? OR n.published = va.version)
		))`, editor, r.uid, editor)
}

func (r repository) asset(ctx context.Context, id string, editor bool) (core.File, error) {
	var record assetRecord
	err := r.visibleAssets(ctx, editor).Select("a.name, a.media_type, a.content").
		Where("a.id = ?", id).Take(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return core.File{}, core.Error(404, "asset_not_found", "文件不存在或无权访问")
	}
	if err != nil {
		return core.File{}, err
	}
	if len(record.Content) == 0 {
		record.Content, err = storage.Read(ctx, r.tx, storage.Asset, id)
		if err != nil {
			return core.File{}, err
		}
	}
	return core.File{Name: record.Name, MediaType: record.MediaType, Data: record.Content}, nil
}

func (r repository) visibleAssetCount(ctx context.Context, ids []string, editor bool) (int, error) {
	var count int64
	err := r.visibleAssets(ctx, editor).Where("a.id IN ?", ids).Count(&count).Error
	return int(count), err
}

func (r repository) linkAssets(ctx context.Context, id string, version int, ids []string) error {
	links := make([]versionAssetRecord, len(ids))
	for i, assetID := range ids {
		links[i] = versionAssetRecord{NodeID: id, Version: version, AssetID: assetID}
	}
	return checkAffected(r.tx.WithContext(ctx).Create(&links))
}
