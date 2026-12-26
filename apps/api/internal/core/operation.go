package core

import (
	"context"
	"database/sql"

	"gorm.io/gorm"

	"yechuan/internal/storage"
)

type operation struct {
	write        bool
	claimed, key string
}

// 先在同一事务中验证会话、预留操作号，再执行业务与审计。写失败允许用原操作号重试。
func (op operation) run(ctx context.Context, db *gorm.DB, identity func(*gorm.DB) (User, error), apply func(*gorm.DB, User) (any, error)) (any, error) {
	opts := &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: !op.write}
	// 写操作需要在等待文集锁后读到最新权限和版本。列表与总数使用一致快照。
	var batch *storage.Batch
	if op.write {
		opts.Isolation = sql.LevelReadCommitted
		ctx, batch = storage.Begin(ctx)
	}
	var commitStarted, committed bool
	defer func() { batch.Finish(commitStarted, committed) }()
	var result any
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		user, err := identity(tx)
		if err != nil {
			return err
		}
		if op.claimed != "" && op.claimed != user.ID {
			return Error(401, "session_changed", "账号已切换，请重新登录")
		}
		if op.write {
			if !validOp.MatchString(op.key) {
				return Error(400, "missing_operation", "缺少有效操作标识")
			}
			if err = reserveOperation(ctx, tx, user.ID, op.key); err != nil {
				return err
			}
		}
		result, err = apply(tx, user)
		if err != nil {
			return err
		}
		if err = batch.Upload(ctx); err != nil {
			return err
		}
		commitStarted = true
		return nil
	}, opts)
	committed = err == nil
	if err != nil {
		return nil, err
	}
	return result, nil
}
