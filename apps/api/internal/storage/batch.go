package storage

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

type batchKey struct{}
type upload struct {
	key       string
	data      []byte
	attempted bool
}

type Batch struct {
	target *Store
	files  []upload
}

// Begin 将待传文件绑定到本次写事务。数据库约束、授权和审计都通过后才上传。
func Begin(ctx context.Context) (context.Context, *Batch) {
	if manager(ctx) == nil {
		return ctx, nil
	}
	b := &Batch{}
	return context.WithValue(ctx, batchKey{}, b), b
}

// 有界并发，首次失败取消剩余任务。所有请求结束后才允许回滚清理。
func (b *Batch) Upload(ctx context.Context) error {
	if b == nil || len(b.files) == 0 {
		return nil
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	for i := range min(parallelism, len(b.files)) {
		wg.Go(func() {
			for j := i; j < len(b.files) && ctx.Err() == nil; j += parallelism {
				file := &b.files[j]
				file.attempted = true
				if err := b.target.client.Put(ctx, file.key, file.data); err != nil {
					cancel()
					return
				}
			}
		})
	}
	wg.Wait()
	if ctx.Err() != nil {
		return ErrUnavailable
	}
	return nil
}

// 事务回调报错时 MySQL 尚未提交。只删除本次尝试的随机键，包括上传响应丢失的情况。
// 已发出 COMMIT 但未收到确定结果时不能删除，对照备份和对象清单人工核对。
func (b *Batch) Finish(commitStarted, committed bool) {
	if b == nil || len(b.files) == 0 || committed {
		return
	}
	if commitStarted {
		slog.Warn("文件事务提交结果未知，请核对 COS 对象与数据库记录")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var failed int
	for _, file := range b.files {
		if file.attempted && (ctx.Err() != nil || b.target.client.Remove(ctx, file.key) != nil) {
			failed++
		}
	}
	if failed > 0 {
		slog.Warn("部分 COS 对象未能回滚，请核对对象清单", "count", failed)
	}
}
