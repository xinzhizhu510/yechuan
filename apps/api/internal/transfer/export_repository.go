package transfer

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"yechuan/internal/core"
	"yechuan/internal/storage"
	"yechuan/internal/team"
)

type exportMetadata struct {
	Version     int    `gorm:"column:version"`
	Name        string `gorm:"column:name"`
	Description string `gorm:"column:description"`
	CanEdit     bool   `gorm:"column:can_edit"`
}

type exportNode struct {
	ID       string `gorm:"column:id"`
	ParentID string `gorm:"column:parent_id"`
	Kind     string `gorm:"column:kind"`
	Title    string `gorm:"column:title"`
	Size     int64  `gorm:"column:size"`
	Version  int    `gorm:"column:version"`
}

type exportAsset struct {
	ID   string `gorm:"column:id"`
	Name string `gorm:"column:name"`
	Size int64  `gorm:"column:size"`
}

type exportRepository struct {
	tx     *gorm.DB
	book   string
	latest bool
}

func (r exportRepository) metadata(ctx context.Context, uid string) (exportMetadata, error) {
	var info exportMetadata
	err := team.SearchableBooks(ctx, r.tx, uid, r.book).Take(&info).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return info, core.Error(404, "book_not_found", "文集不存在或无权访问")
	}
	return info, err
}

// 清单、正文和资源沿同一事务内的同一组版本指针读取，避免导出期间混入其它版本。
func (r exportRepository) snapshots(ctx context.Context) *gorm.DB {
	return r.tx.WithContext(ctx).Table("nodes AS n").
		Joins("JOIN node_versions AS v ON v.node_id=n.id AND v.version=IF(?,n.version,n.published)", r.latest).
		Where("n.book_id=? AND n.trash_root=''", r.book)
}

func (r exportRepository) nodes(ctx context.Context) ([]exportNode, error) {
	var rows []exportNode
	err := r.snapshots(ctx).Select("n.id,n.parent_id,n.kind,v.title,v.version,OCTET_LENGTH(v.body) AS size").
		Order("n.position,n.id").Limit(maxArchiveNodes + 1).Find(&rows).Error
	return rows, err
}

// 只为可见节点补查缺失父级的关系，既不读取未发布标题，也不让无关草稿占用导出限额。
func (r exportRepository) parents(ctx context.Context, ids []string) (map[string]string, error) {
	var rows []exportNode
	err := r.tx.WithContext(ctx).Table("nodes").Select("id,parent_id").
		Where("book_id=? AND trash_root='' AND published=0 AND id IN ?", r.book, ids).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	result := make(map[string]string, len(rows))
	for _, row := range rows {
		result[row.ID] = row.ParentID
	}
	return result, nil
}

func (r exportRepository) referenced(ctx context.Context) *gorm.DB {
	// 副本文档可能仍引用已移入回收站的原件所上传的附件，按当前引用授权并校验资源归属。
	refs := r.snapshots(ctx).Select("va.asset_id").
		Joins("JOIN version_assets AS va ON va.node_id=v.node_id AND va.version=v.version")
	return r.tx.WithContext(ctx).Table("assets AS a").
		Joins("JOIN nodes AS src ON src.id=a.node_id AND src.book_id=?", r.book).
		Where("a.id IN (?)", refs)
}

func (r exportRepository) assets(ctx context.Context, limit int) ([]exportAsset, error) {
	var rows []exportAsset
	err := r.referenced(ctx).Joins("LEFT JOIN storage_objects AS o ON o.kind=? AND o.record_id=a.id", storage.Asset).
		Select("a.id,a.name,COALESCE(o.size_bytes,OCTET_LENGTH(a.content)) AS size").
		Order("a.id").Limit(limit + 1).Find(&rows).Error
	return rows, err
}

// 预算校验通过后按行读出大字段，内存中无需同时保留全部原文、附件和压缩包。
func (r exportRepository) stream(ctx context.Context, assets bool, write func(string, []byte) error) error {
	q := r.snapshots(ctx).Select("n.id,v.body").Where("n.kind='doc'").Order("n.position,n.id")
	if assets {
		q = r.referenced(ctx).Select("a.id,a.content").Order("a.id")
	}
	rows, err := q.Rows()
	if err != nil {
		return err
	}
	defer rows.Close()
	var remote []string
	for rows.Next() {
		var id string
		var data []byte
		if err := rows.Scan(&id, &data); err != nil {
			return err
		}
		if assets && len(data) == 0 {
			remote = append(remote, id)
			continue
		}
		if err := write(id, data); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	return storage.StreamAssets(ctx, r.tx, remote, write)
}
