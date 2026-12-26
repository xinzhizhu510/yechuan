package storage

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"gorm.io/gorm"
)

// RunMigrations 只消费已经提交的任务。在进程退出时取消当前文件事务，重启继续处理 pending 项。
func (m *Manager) RunMigrations(ctx context.Context, db *gorm.DB) {
	delay := time.Duration(0)
	failures := 0
	for ctx.Err() == nil {
		if delay > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}
		}
		step, stop := context.WithTimeout(ctx, 80*time.Second)
		worked, err := m.processNext(step, db)
		stop()
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			// 事务无法提交时不越过当前项。日志不包含 SQL、对象地址、文件数据和凭据。
			failures = min(5, failures+1)
			delay = time.Second << uint(failures-1)
			slog.Warn("文件迁移事务未完成，稍后继续", "retrySeconds", int(delay.Seconds()))
			continue
		}
		failures = 0
		delay = 0
		if !worked {
			delay = time.Second
		}
	}
}

func (job Migration) destination(s Settings) (Store, error) {
	// 版本为零时部署环境仍可能在重启时变化，不能把同一任务写入两个桶或目录。
	if job.Version != s.Version || job.Bucket != s.Config.Bucket || job.Region != s.Config.Region ||
		job.Prefix != strings.TrimSuffix(s.Config.Prefix, "/") || !s.Config.CredentialsSet() {
		return Store{}, ErrMigrationConfig
	}
	store, err := s.Config.Open()
	if err != nil {
		return Store{}, ErrMigrationConfig
	}
	return store, nil
}
