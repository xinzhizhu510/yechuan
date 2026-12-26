package storage

import (
	"context"
	"database/sql"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 一次事务仅处理一个文件。所有进程均锁同一待办队首，云端请求期间不占用任务行排他锁，
// 进度查询和取消请求可以正常返回。文件切换、明细及计数在同一个提交中生效。
func (m *Manager) processNext(ctx context.Context, db *gorm.DB) (bool, error) {
	id, err := activeID(ctx, db)
	if err != nil || id == "" {
		return false, err
	}
	var cleanup func()
	err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var item migrationItem
		err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("job_id=? AND state='pending'", id).Order("kind,record_id").Take(&item).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		job, err := loadJob(ctx, tx, id, false)
		if err != nil {
			return err
		}
		switch job.Status {
		case Queued:
			// 领取和处理分开提交，即使单个大文件耗时较长，页面也能看到 running。
			return tx.WithContext(ctx).Model(&Migration{}).Where("id=? AND status=?", id, Queued).
				Updates(map[string]any{"status": Running, "updated_at": gorm.Expr("UTC_TIMESTAMP(6)")}).Error
		case Cancelling:
			job.Status = Cancelled
			return persistProgress(ctx, tx, &job)
		case Running:
		default:
			return nil
		}
		if item.JobID == "" {
			return ErrIntegrity
		}
		settings, err := m.load(ctx, tx, "")
		if err != nil {
			return err
		}
		if err := tx.SavePoint("before_move").Error; err != nil {
			return err
		}
		store, moveErr := job.destination(settings)
		var discard func()
		if moveErr == nil {
			// 任务 ID 同时作为不可变对象键的随机部分。意外中断后可覆盖本次未登记的副本。
			discard, moveErr = store.Move(ctx, tx, job.Target, item.Kind, item.RecordID, item.Size, job.ID, item.SourceKey)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if moveErr != nil {
			// 锁在保存点之前取得。先撤回单个文件的部分写入，再提交失败计数和脱敏错误。
			if err := tx.RollbackTo("before_move").Error; err != nil {
				return err
			}
			cleanup = discard
			item.State = "failed"
			item.FailureCode = moveFailureCode(moveErr)
		} else {
			item.State = "done"
		}
		return completeItem(ctx, tx, item)
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	// 只有失败项已落库、文件写入明确回滚时才可清理。提交响应丢失时不能误删成功对象。
	if err == nil && cleanup != nil {
		cleanup()
	}
	return true, err
}

func completeItem(ctx context.Context, tx *gorm.DB, item migrationItem) error {
	job, err := loadJob(ctx, tx, item.JobID, true)
	if err != nil {
		return err
	}
	if job.Status != Running && job.Status != Cancelling {
		return ErrMigrationState
	}
	result := tx.WithContext(ctx).Model(&item).Where("state='pending'").
		Updates(map[string]any{"state": item.State, "failure_code": item.FailureCode})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrMigrationState
	}
	if item.State == "done" {
		job.Succeeded++
		job.MovedBytes += item.Size
	} else {
		job.Failed++
	}
	job.Status = job.finalStatus()
	return persistProgress(ctx, tx, &job)
}
