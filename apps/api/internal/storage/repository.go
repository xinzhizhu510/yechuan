package storage

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"sync"

	"gorm.io/gorm"
)

type object struct {
	Kind   string `gorm:"column:kind;primaryKey"`
	ID     string `gorm:"column:record_id;primaryKey"`
	Bucket string `gorm:"column:bucket"`
	Region string `gorm:"column:region"`
	Key    string `gorm:"column:object_key"`
	Size   int64  `gorm:"column:size_bytes"`
	Digest []byte `gorm:"column:sha256"`
}

func (object) TableName() string { return "storage_objects" }

// Stage 返回是否由 COS 存储文件。配置为 COS 的写入不能静默降级，或绕过事务上传。
func Stage(ctx context.Context, tx *gorm.DB, kind, id string, data []byte) (bool, error) {
	b, _ := tx.Statement.Context.Value(batchKey{}).(*Batch)
	if b == nil || !validSize(kind, int64(len(data))) || !safeID.MatchString(id) {
		return false, ErrUnavailable
	}
	// 整个文集和所有附件共用一个写目标，普通业务请求无需读取或解密配置。
	if b.target == nil {
		target, err := manager(ctx).resolve(ctx, tx, true)
		if err != nil {
			return false, err
		}
		b.target = &target
	}
	s := b.target
	if !s.writeCOS {
		return false, nil
	}
	var nonce [16]byte
	rand.Read(nonce[:])
	key := s.prefix + "/" + kind + "/" + id + "/" + hex.EncodeToString(nonce[:])
	digest := sha256.Sum256(data)
	obj := object{Kind: kind, ID: id, Bucket: s.bucket, Region: s.region, Key: key, Size: int64(len(data)), Digest: digest[:]}
	if err := tx.WithContext(ctx).Create(&obj).Error; err != nil {
		return false, err
	}
	b.files = append(b.files, upload{key: key, data: data})
	return true, nil
}

// Read 只在业务仓储验证版本、成员或分享权限后调用。空占位没有映射时禁止返回空文件。
func Read(ctx context.Context, tx *gorm.DB, kind, id string) ([]byte, error) {
	var obj object
	q := tx.WithContext(ctx).Where("kind=? AND record_id=?", kind, id).Limit(1).Find(&obj)
	if q.Error != nil {
		return nil, q.Error
	}
	if q.RowsAffected != 1 {
		return nil, ErrIntegrity
	}
	s, err := manager(ctx).resolve(ctx, tx, false)
	if err != nil {
		return nil, err
	}
	return s.read(ctx, obj)
}

// StreamAssets 沿用已经授权的 ID，在数据库游标关闭后一次获取位置。
// 每批最多四份附件，限制内存占用。按原顺序写 ZIP，写入过程不共享压缩器。
func StreamAssets(ctx context.Context, tx *gorm.DB, ids []string, write func(string, []byte) error) error {
	if len(ids) == 0 {
		return nil
	}
	var objects []object
	if err := tx.WithContext(ctx).Where("kind=? AND record_id IN ?", Asset, ids).Order("record_id").Find(&objects).Error; err != nil {
		return err
	}
	if len(objects) != len(ids) {
		return ErrIntegrity
	}
	s, err := manager(ctx).resolve(ctx, tx, false)
	if err != nil {
		return err
	}
	for len(objects) > 0 {
		batch := objects[:min(parallelism, len(objects))]
		files := make([][]byte, len(batch))
		failures := make([]error, len(batch))
		var wg sync.WaitGroup
		for i, obj := range batch {
			wg.Go(func() {
				files[i], failures[i] = s.read(ctx, obj)
			})
		}
		wg.Wait()
		for i, obj := range batch {
			if failures[i] != nil {
				return failures[i]
			}
			if err := write(obj.ID, files[i]); err != nil {
				return err
			}
		}
		objects = objects[len(batch):]
	}
	return nil
}
