package storage

import (
	"errors"
	"time"
)

const (
	Queued     = "queued"
	Running    = "running"
	Cancelling = "cancelling"
	Completed  = "completed"
	Partial    = "partial"
	Failed     = "failed"
	Cancelled  = "cancelled"
)

var (
	ErrMigrationBusy      = errors.New("已有文件迁移任务在执行，请等待任务结束后再操作")
	ErrMigrationMissing   = errors.New("迁移任务不存在")
	ErrMigrationState     = errors.New("任务状态已变化，请刷新后再操作")
	ErrMigrationEmpty     = errors.New("来源中没有符合条件的文件，请刷新迁移预览")
	ErrMigrationConfig    = errors.New("请先在文件存储设置中配置可用的腾讯云 COS")
	ErrMigrationDirection = errors.New("请选择从 MySQL 到 COS 或从 COS 到 MySQL")
)

type MigrationTotals struct {
	Assets     int64 `gorm:"column:assets"`
	Imports    int64 `gorm:"column:imports"`
	TotalFiles int64 `gorm:"column:total_files"`
	TotalBytes int64 `gorm:"column:total_bytes"`
}

type Migration struct {
	ID              string `gorm:"column:id;primaryKey"`
	CreatedBy       string `gorm:"column:created_by"`
	Source          string `gorm:"column:source"`
	Target          string `gorm:"column:target"`
	Version         uint32 `gorm:"column:version"`
	RetryOf         string `gorm:"column:retry_of"`
	Status          string `gorm:"column:status"`
	MigrationTotals `gorm:"embedded"`
	Succeeded       int64      `gorm:"column:succeeded"`
	Failed          int64      `gorm:"column:failed"`
	MovedBytes      int64      `gorm:"column:moved_bytes"`
	CreatedAt       time.Time  `gorm:"column:created_at;autoCreateTime:false"`
	UpdatedAt       time.Time  `gorm:"column:updated_at;autoUpdateTime:false"`
	FinishedAt      *time.Time `gorm:"column:finished_at"`
	Bucket          string     `gorm:"column:bucket"`
	Region          string     `gorm:"column:region"`
	Prefix          string     `gorm:"column:prefix"`
}

func (Migration) TableName() string { return "storage_migrations" }

type migrationItem struct {
	JobID       string `gorm:"column:job_id;primaryKey"`
	Kind        string `gorm:"column:kind;primaryKey"`
	RecordID    string `gorm:"column:record_id;primaryKey"`
	Size        int64  `gorm:"column:size_bytes"`
	State       string `gorm:"column:state"`
	SourceKey   string `gorm:"column:source_key"`
	FailureCode string `gorm:"column:failure_code"`
}

func (migrationItem) TableName() string { return "storage_migration_items" }

type MigrationFailure struct {
	Kind     string `gorm:"column:kind"`
	RecordID string `gorm:"column:record_id"`
	Size     int64  `gorm:"column:size_bytes"`
	Code     string `gorm:"column:failure_code"`
}

type MigrationPlan struct {
	MigrationTotals
	Configured bool
	Version    uint32
	ActiveID   string
}

func validDirection(source, target string) bool {
	return source == "mysql" && target == "cos" || source == "cos" && target == "mysql"
}

func (job Migration) finalStatus() string {
	switch {
	case job.Succeeded+job.Failed < job.TotalFiles:
		if job.Status == Cancelling {
			return Cancelled
		}
		return Running
	case job.Failed == 0:
		return Completed
	case job.Succeeded == 0:
		return Failed
	default:
		return Partial
	}
}

func moveFailureCode(err error) string {
	switch {
	case errors.Is(err, ErrSourceChanged):
		return "source_changed"
	case errors.Is(err, ErrIntegrity):
		return "file_integrity"
	case errors.Is(err, ErrUnavailable):
		return "file_storage_unavailable"
	case errors.Is(err, ErrMigrationConfig):
		return "storage_config_changed"
	default:
		return "file_migration_failed"
	}
}
