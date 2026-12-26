package core

import (
	"context"
	"errors"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

func Migrate(ctx context.Context, db *gorm.DB) error {
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS operations(user_id CHAR(32) CHARACTER SET ascii NOT NULL, op_id CHAR(36) CHARACTER SET ascii NOT NULL, created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP, PRIMARY KEY(user_id,op_id)) ENGINE=InnoDB`,
		`CREATE TABLE IF NOT EXISTS audit_log(id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,user_id CHAR(32) NOT NULL,action VARCHAR(96) NOT NULL,book_id CHAR(32) NOT NULL,object_id CHAR(32) NOT NULL,result VARCHAR(16) NOT NULL DEFAULT 'success',created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,INDEX(book_id,created_at)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	} {
		if err := db.WithContext(ctx).Exec(q).Error; err != nil {
			return err
		}
	}
	// 历史审计只和成功的业务事务一起提交，升级时据此补齐结果。
	var count int64
	if err := db.WithContext(ctx).Table("information_schema.columns").Where("table_schema=DATABASE() AND table_name=? AND column_name=?", "audit_log", "result").Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		if err := db.WithContext(ctx).Exec("ALTER TABLE audit_log ADD COLUMN result VARCHAR(16) NOT NULL DEFAULT 'success'").Error; err != nil {
			return err
		}
	}
	return Ready(ctx, db)
}

func Ready(ctx context.Context, db *gorm.DB) error {
	rows, err := db.WithContext(ctx).Raw("SELECT o.op_id,a.action,a.result FROM operations o,audit_log a LIMIT 0").Rows()
	if err != nil {
		return err
	}
	return rows.Close()
}

type auditRecord struct {
	UserID   string `gorm:"column:user_id"`
	Action   string `gorm:"column:action"`
	BookID   string `gorm:"column:book_id"`
	ObjectID string `gorm:"column:object_id"`
	Result   string `gorm:"column:result"`
}

func (auditRecord) TableName() string { return "audit_log" }

func Audit(ctx context.Context, tx *gorm.DB, uid, action, bookID, objectID string) error {
	return tx.WithContext(ctx).Create(&auditRecord{UserID: uid, Action: action, BookID: bookID, ObjectID: objectID, Result: "success"}).Error
}

type operationKey struct {
	UserID string `gorm:"column:user_id;primaryKey"`
	ID     string `gorm:"column:op_id;primaryKey"`
}

func (operationKey) TableName() string { return "operations" }

func reserveOperation(ctx context.Context, tx *gorm.DB, uid, key string) error {
	err := tx.WithContext(ctx).Create(&operationKey{UserID: uid, ID: key}).Error
	var dbErr *mysql.MySQLError
	if errors.As(err, &dbErr) && dbErr.Number == 1062 {
		return Error(409, "duplicate", "已处理过此操作，请刷新确认结果")
	}
	return err
}
