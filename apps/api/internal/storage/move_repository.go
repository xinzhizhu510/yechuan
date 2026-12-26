package storage

import (
	"bytes"
	"context"
	"database/sql"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 分段格式必须与 transfer 保存导入原件时一致。
const movePartSize = 4 << 20

type movePart struct {
	BookID  string `gorm:"column:book_id;primaryKey"`
	Number  int    `gorm:"column:part_number;primaryKey;autoIncrement:false"`
	Content []byte `gorm:"column:content"`
}

func (movePart) TableName() string { return "book_import_parts" }

type moveRepository struct {
	tx       *gorm.DB
	kind, id string
	size     int64
}

func (r moveRepository) locked(ctx context.Context) *gorm.DB {
	return r.tx.WithContext(ctx).Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate})
}

func (r moveRepository) lockSource(ctx context.Context) (moveSource, error) {
	var src moveSource
	// 先锁定所属记录，再检查分段和对象映射。COS 上的原件虽然没有分段，仍须有报告。
	if r.kind == Import {
		var row struct {
			Report []byte `gorm:"column:report"`
		}
		err := r.locked(ctx).Table("book_imports").Select("report").Where("book_id=?", r.id).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return src, ErrSourceChanged
		}
		if err != nil {
			return src, err
		}
		src.originalHash, err = originalDigest(row.Report, r.id)
		if err != nil {
			return src, err
		}
	}
	data, err := r.content(ctx)
	if err != nil {
		return src, err
	}
	src.local = data
	var remote object
	mapping := r.locked(ctx).Where("kind=? AND record_id=?", r.kind, r.id).Limit(1).Find(&remote)
	if mapping.Error != nil {
		return src, mapping.Error
	}
	if mapping.RowsAffected != 0 {
		if remote.Kind != r.kind || remote.ID != r.id {
			return src, ErrIntegrity
		}
		src.remote = &remote
	}
	return src, nil
}

func (r moveRepository) content(ctx context.Context) ([]byte, error) {
	if r.kind == Asset {
		var row struct {
			Content []byte `gorm:"column:content"`
		}
		// 复制期间允许分享请求持共享锁读取同一附件。真正切换位置时由 UPDATE 取得排他锁。
		err := r.tx.WithContext(ctx).Clauses(clause.Locking{Strength: clause.LockingStrengthShare}).
			Table("assets").Select("content").Where("id=?", r.id).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSourceChanged
		}
		return row.Content, err
	}

	// 逐段读取，避免损坏的分段表触发无界分配。游标关闭后才在同一事务执行下一条语句。
	rows, err := r.locked(ctx).Table("book_import_parts").Select("part_number,content").
		Where("book_id=?", r.id).Order("part_number").Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var data []byte
	for rows.Next() {
		var number int
		var part sql.RawBytes
		if err := rows.Scan(&number, &part); err != nil {
			return nil, err
		}
		data, err = appendPart(data, number, part, int(r.size))
		if err != nil {
			return nil, err
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(data) > 0 && int64(len(data)) != r.size {
		return nil, ErrIntegrity
	}
	return data, nil
}

// appendPart 同时校验起始编号、顺序、每段长度以及最后一段的边界。
func appendPart(data []byte, number int, part []byte, size int) ([]byte, error) {
	offset := len(data)
	if offset >= size || number != offset/movePartSize || len(part) != min(size-offset, movePartSize) {
		return nil, ErrIntegrity
	}
	if offset == 0 {
		data = make([]byte, 0, size)
	}
	return append(data, part...), nil
}

func moveAffected(result *gorm.DB, want int64) error {
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != want {
		return ErrSourceChanged
	}
	return nil
}

func (r moveRepository) register(ctx context.Context, obj object) error {
	if err := moveAffected(r.tx.WithContext(ctx).Create(&obj), 1); err != nil {
		return err
	}
	if r.kind == Asset {
		return moveAffected(r.tx.WithContext(ctx).Table("assets").Where("id=? AND OCTET_LENGTH(content)=?", r.id, r.size).
			Update("content", []byte{}), 1)
	}
	count := (r.size + movePartSize - 1) / movePartSize
	return moveAffected(r.tx.WithContext(ctx).Where("book_id=?", r.id).Delete(&movePart{}), count)
}

func (r moveRepository) restore(ctx context.Context, obj object, data []byte) error {
	if r.kind == Asset {
		result := r.tx.WithContext(ctx).Table("assets").Where("id=? AND OCTET_LENGTH(content)=0", r.id).
			Update("content", data)
		if err := moveAffected(result, 1); err != nil {
			return err
		}
	} else {
		for offset := 0; offset < len(data); offset += movePartSize {
			part := movePart{BookID: r.id, Number: offset / movePartSize, Content: data[offset:min(offset+movePartSize, len(data))]}
			if err := moveAffected(r.tx.WithContext(ctx).Create(&part), 1); err != nil {
				return err
			}
		}
	}
	actual, err := r.content(ctx)
	if err != nil {
		return err
	}
	if !bytes.Equal(actual, data) {
		return ErrIntegrity
	}

	// 完整回读后只移除映射。旧备份或正在读取的请求仍可能引用原 COS 对象。
	return moveAffected(r.tx.WithContext(ctx).Where("kind=? AND record_id=? AND object_key=?", r.kind, r.id, obj.Key).Delete(&object{}), 1)
}
