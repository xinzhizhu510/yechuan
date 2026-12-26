package storage

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 按不可变的文件 ID 去重，含回收站、历史草稿和仅上传尚未引用的附件。
// 明细只保存位置与大小，读取正文和校验分段留给后台单文件事务。
const localSources = `SELECT 'assets' AS kind,a.id AS record_id,OCTET_LENGTH(a.content) AS size_bytes,'' AS source_key
    FROM assets a LEFT JOIN storage_objects o ON o.kind='assets' AND o.record_id=a.id
    WHERE o.record_id IS NULL
    UNION ALL
    SELECT 'imports',b.book_id,COALESCE(SUM(OCTET_LENGTH(p.content)),0),''
    FROM book_imports b LEFT JOIN storage_objects o ON o.kind='imports' AND o.record_id=b.book_id
    LEFT JOIN book_import_parts p ON p.book_id=b.book_id WHERE o.record_id IS NULL GROUP BY b.book_id`
const remoteSources = `SELECT kind,record_id,size_bytes,object_key AS source_key FROM storage_objects`
const sumFiles = `SELECT COALESCE(SUM(kind='assets'),0) AS assets,COALESCE(SUM(kind='imports'),0) AS imports,
    COUNT(*) AS total_files,COALESCE(SUM(size_bytes),0) AS total_bytes FROM `

func sourcesSQL(source string) string {
	if source == "cos" {
		return remoteSources
	}
	return localSources
}

func activeID(ctx context.Context, tx *gorm.DB) (string, error) {
	var job Migration
	err := tx.WithContext(ctx).Select("id").Where("active=1").Limit(1).Find(&job).Error
	return job.ID, err
}

func ensureIdle(ctx context.Context, tx *gorm.DB) error {
	id, err := activeID(ctx, tx)
	if err != nil {
		return err
	}
	if id != "" {
		return ErrMigrationBusy
	}
	return nil
}

func (m *Manager) PreviewMigration(ctx context.Context, tx *gorm.DB, source, target string) (MigrationPlan, error) {
	var plan MigrationPlan
	if !validDirection(source, target) {
		return plan, ErrMigrationDirection
	}
	s, err := m.Settings(ctx, tx)
	if err != nil {
		return plan, err
	}
	plan.Version, plan.Configured = s.Version, s.CredentialsSet()
	plan.ActiveID, err = activeID(ctx, tx)
	if err != nil {
		return plan, err
	}
	err = tx.WithContext(ctx).Raw(sumFiles + "(" + sourcesSQL(source) + ") AS files").Scan(&plan.MigrationTotals).Error
	return plan, err
}

func MigrationByID(ctx context.Context, tx *gorm.DB, id string) (Migration, error) {
	return loadJob(ctx, tx, id, false)
}

func loadJob(ctx context.Context, tx *gorm.DB, id string, lock bool) (Migration, error) {
	var job Migration
	q := tx.WithContext(ctx)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := q.Where("id=?", id).Take(&job).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return job, ErrMigrationMissing
	}
	return job, err
}

func ListMigrations(ctx context.Context, tx *gorm.DB, offset, limit int) ([]Migration, int64, error) {
	var count int64
	var jobs []Migration
	q := tx.WithContext(ctx).Model(&Migration{})
	if err := q.Count(&count).Error; err != nil {
		return nil, 0, err
	}
	err := q.Order("created_at DESC,id DESC").Offset(offset).Limit(limit).Find(&jobs).Error
	return jobs, count, err
}

func ListMigrationFailures(ctx context.Context, tx *gorm.DB, id string, offset, limit int) ([]MigrationFailure, int64, error) {
	job, err := MigrationByID(ctx, tx, id)
	if err != nil {
		return nil, 0, err
	}
	var failures []MigrationFailure
	err = tx.WithContext(ctx).Model(&migrationItem{}).Select("kind,record_id,size_bytes,failure_code").
		Where("job_id=? AND state='failed'", id).Order("kind,record_id").Offset(offset).Limit(limit).Find(&failures).Error
	return failures, job.Failed, err
}

// 与文件写入、配置切换共用单行锁。文件清单和审计均属于请求事务，提交前后台不可见。
func (m *Manager) StartMigration(ctx context.Context, tx *gorm.DB, job Migration) (Migration, error) {
	s, err := m.settings(ctx, tx, "UPDATE")
	if err != nil {
		return job, err
	}
	if err := ensureIdle(ctx, tx); err != nil {
		return job, err
	}
	if job.RetryOf != "" {
		previous, err := MigrationByID(ctx, tx, job.RetryOf)
		if err != nil {
			return job, err
		}
		if previous.Failed == 0 {
			return job, ErrMigrationState
		}
		job.Source, job.Target = previous.Source, previous.Target
	}
	if !validDirection(job.Source, job.Target) {
		return job, ErrMigrationDirection
	}
	if job.Version != s.Version {
		return job, ErrSettingsConflict
	}
	if !s.CredentialsSet() {
		return job, ErrMigrationConfig
	}
	job.Bucket, job.Region, job.Prefix = s.Config.Bucket, s.Config.Region, strings.TrimSuffix(s.Config.Prefix, "/")
	job.Status = Queued
	job.CreatedAt = time.Now().UTC().Truncate(time.Microsecond)
	job.UpdatedAt = job.CreatedAt
	if err := tx.WithContext(ctx).Create(&job).Error; err != nil {
		return job, err
	}
	sql := `INSERT INTO storage_migration_items(job_id,kind,record_id,size_bytes,source_key)
        SELECT ?,f.kind,f.record_id,f.size_bytes,f.source_key FROM (` + sourcesSQL(job.Source) + `) AS f`
	args := []any{job.ID}
	if job.RetryOf != "" {
		// 原失败项可能已被别的任务迁走。只选目前仍位于来源的记录。
		sql += ` JOIN storage_migration_items prior ON prior.job_id=? AND prior.state='failed'
            AND prior.kind=f.kind AND prior.record_id=f.record_id`
		args = append(args, job.RetryOf)
	}
	if err := tx.WithContext(ctx).Exec(sql, args...).Error; err != nil {
		return job, err
	}
	if err := tx.WithContext(ctx).Raw(sumFiles+"storage_migration_items WHERE job_id=?", job.ID).Scan(&job.MigrationTotals).Error; err != nil {
		return job, err
	}
	if job.TotalFiles == 0 {
		return job, ErrMigrationEmpty
	}
	err = tx.WithContext(ctx).Model(&job).Updates(map[string]any{
		"assets": job.Assets, "imports": job.Imports, "total_files": job.TotalFiles, "total_bytes": job.TotalBytes,
	}).Error
	return job, err
}

func persistProgress(ctx context.Context, tx *gorm.DB, job *Migration) error {
	job.UpdatedAt = time.Now().UTC().Truncate(time.Microsecond)
	if job.Status != Running && job.Status != Cancelling {
		ended := job.UpdatedAt
		job.FinishedAt = &ended
	}
	return tx.WithContext(ctx).Model(job).Select("status", "succeeded", "failed", "moved_bytes", "updated_at", "finished_at").Updates(job).Error
}

func CancelMigration(ctx context.Context, tx *gorm.DB, id string) (Migration, error) {
	job, err := loadJob(ctx, tx, id, true)
	if err != nil {
		return job, err
	}
	switch job.Status {
	case Queued:
		job.Status = Cancelled
	case Running:
		job.Status = Cancelling
	default:
		return job, ErrMigrationState
	}
	err = persistProgress(ctx, tx, &job)
	return job, err
}
