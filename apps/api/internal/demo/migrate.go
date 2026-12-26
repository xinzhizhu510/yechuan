package demo

import (
	"context"
	"errors"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const createDemo = `CREATE TABLE IF NOT EXISTS demo_documents (
    id VARCHAR(64) PRIMARY KEY,
    title VARCHAR(255) NOT NULL,
    section VARCHAR(255) NOT NULL,
    body MEDIUMTEXT NOT NULL,
    position INT UNSIGNED NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`

// Migrate 仅由 migrate 子命令调用。MySQL 的 DDL 会隐式提交，
// 因此建表需能安全重入，示例内容与写入标记单独在同一事务提交。
func (s Store) Migrate(ctx context.Context, seed bool) error {
	if err := s.DB.WithContext(ctx).Exec(createDemo).Error; err != nil {
		return err
	}
	if err := s.Ready(ctx); err != nil {
		return err
	}
	if !seed {
		return nil
	}
	if err := s.DB.WithContext(ctx).Exec(`CREATE TABLE IF NOT EXISTS demo_seeds (
        name VARCHAR(64) PRIMARY KEY,
        applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
    ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`).Error; err != nil {
		return err
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 同一批示例只初始化一次，再次部署不覆盖已编辑内容，也不恢复已删行。
		if err := tx.Table("demo_seeds").Create(map[string]any{"name": "initial"}).Error; err != nil {
			var dbErr *mysql.MySQLError
			if errors.As(err, &dbErr) && dbErr.Number == 1062 {
				return nil
			}
			return err
		}
		rows := make([]sampleRecord, len(samples))
		for i, doc := range samples {
			rows[i] = sampleRecord{Document: doc, Position: i}
		}
		return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error
	})
}
