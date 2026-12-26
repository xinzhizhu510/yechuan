package storage

import (
	"context"

	"gorm.io/gorm"
)

// 只为 COS 对象登记位置，保留原有 BLOB 和原件分段，旧库升级不重写文件。
func Migrate(ctx context.Context, db *gorm.DB) error {
	err := db.WithContext(ctx).Exec(`CREATE TABLE IF NOT EXISTS storage_objects (
        kind ENUM('assets','imports') NOT NULL,
        record_id CHAR(32) NOT NULL,
        bucket VARCHAR(128) NOT NULL,
        region VARCHAR(64) NOT NULL,
        object_key VARCHAR(512) NOT NULL,
        size_bytes INT UNSIGNED NOT NULL,
        sha256 BINARY(32) NOT NULL,
        PRIMARY KEY(kind,record_id),
        UNIQUE KEY by_object(bucket,region,object_key)
    ) ENGINE=InnoDB DEFAULT CHARSET=ascii COLLATE=ascii_bin`).Error
	if err != nil {
		return err
	}
	// 预置单行锁定目标。重复迁移不得覆盖已保存的配置或重置并发版本。
	if err := db.WithContext(ctx).Exec(`CREATE TABLE IF NOT EXISTS storage_settings (
        singleton TINYINT UNSIGNED NOT NULL PRIMARY KEY CHECK (singleton=1),
        version INT UNSIGNED NOT NULL DEFAULT 0,
        sealed_config BLOB NULL,
        CHECK ((version=0 AND sealed_config IS NULL) OR (version>0 AND sealed_config IS NOT NULL))
    ) ENGINE=InnoDB`).Error; err != nil {
		return err
	}
	if err := db.WithContext(ctx).Exec("INSERT INTO storage_settings(singleton) VALUES (1) ON DUPLICATE KEY UPDATE singleton=1").Error; err != nil {
		return err
	}
	for _, query := range migrationTables {
		if err := db.WithContext(ctx).Exec(query).Error; err != nil {
			return err
		}
	}
	return Ready(ctx, db)
}

func Ready(ctx context.Context, db *gorm.DB) error {
	rows, err := db.WithContext(ctx).Raw("SELECT kind,record_id,bucket,region,object_key,size_bytes,sha256 FROM storage_objects LIMIT 0").Rows()
	if err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	rows, err = db.WithContext(ctx).Raw(`SELECT j.id,j.created_by,j.source,j.target,j.version,j.retry_of,j.status,j.active,
        j.assets,j.imports,j.total_files,j.total_bytes,j.succeeded,j.failed,j.moved_bytes,j.created_at,j.updated_at,
        j.finished_at,j.bucket,j.region,j.prefix,i.job_id,i.kind,i.record_id,i.size_bytes,i.source_key,i.state,i.failure_code
        FROM storage_migrations j,storage_migration_items i LIMIT 0`).Rows()
	if err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	var version uint32
	return db.WithContext(ctx).Raw("SELECT version FROM storage_settings WHERE singleton=1 AND (version=0 OR sealed_config IS NOT NULL)").Row().Scan(&version)
}

// 生成列的唯一索引使排他执行在跨进程和重启时也成立。明细是启动时的快照，不复制文件正文。
var migrationTables = []string{
	`CREATE TABLE IF NOT EXISTS storage_migrations (
        id CHAR(32) PRIMARY KEY,
        created_by CHAR(32) NOT NULL,
        source ENUM('mysql','cos') NOT NULL,
        target ENUM('mysql','cos') NOT NULL,
        version INT UNSIGNED NOT NULL,
        retry_of CHAR(32) NOT NULL DEFAULT '',
        status ENUM('queued','running','cancelling','completed','partial','failed','cancelled') NOT NULL,
        active TINYINT GENERATED ALWAYS AS (IF(status IN ('queued','running','cancelling'),1,NULL)) STORED,
        assets BIGINT UNSIGNED NOT NULL DEFAULT 0, imports BIGINT UNSIGNED NOT NULL DEFAULT 0,
        total_files BIGINT UNSIGNED NOT NULL DEFAULT 0, total_bytes BIGINT UNSIGNED NOT NULL DEFAULT 0,
        succeeded BIGINT UNSIGNED NOT NULL DEFAULT 0, failed BIGINT UNSIGNED NOT NULL DEFAULT 0,
        moved_bytes BIGINT UNSIGNED NOT NULL DEFAULT 0,
        created_at DATETIME(6) NOT NULL, updated_at DATETIME(6) NOT NULL, finished_at DATETIME(6) NULL,
        bucket VARCHAR(128) NOT NULL, region VARCHAR(64) NOT NULL, prefix VARCHAR(384) NOT NULL,
        UNIQUE KEY one_active(active), INDEX by_created(created_at,id),
        FOREIGN KEY (created_by) REFERENCES users(id)
    ) ENGINE=InnoDB DEFAULT CHARSET=ascii COLLATE=ascii_bin`,
	`CREATE TABLE IF NOT EXISTS storage_migration_items (
        job_id CHAR(32) NOT NULL,
        kind ENUM('assets','imports') NOT NULL, record_id CHAR(32) NOT NULL,
        size_bytes BIGINT UNSIGNED NOT NULL, source_key VARCHAR(512) NOT NULL,
        state ENUM('pending','done','failed') NOT NULL DEFAULT 'pending',
        failure_code VARCHAR(48) NOT NULL DEFAULT '',
        PRIMARY KEY(job_id,kind,record_id), INDEX by_state(job_id,state,kind,record_id),
        FOREIGN KEY (job_id) REFERENCES storage_migrations(id)
    ) ENGINE=InnoDB DEFAULT CHARSET=ascii COLLATE=ascii_bin`,
}
