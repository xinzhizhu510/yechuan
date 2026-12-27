package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"yechuan/internal/aiadmin"
	"yechuan/internal/comments"
	"yechuan/internal/connector"
	"yechuan/internal/core"
	"yechuan/internal/demo"
	"yechuan/internal/httpapi"
	"yechuan/internal/library"
	"yechuan/internal/share"
	"yechuan/internal/storage"
	"yechuan/internal/team"
	"yechuan/internal/transfer"
)

type readinessStore struct{ demo.Store }

func (s readinessStore) Ready(ctx context.Context) error {
	if err := s.Store.Ready(ctx); err != nil {
		return err
	}
	for _, ready := range []func(context.Context, *gorm.DB) error{core.Ready, team.Ready, library.Ready, comments.Ready, share.Ready, transfer.Ready, storage.Ready, aiadmin.Ready, connector.Ready, connector.EventsReady} {
		if err := ready(ctx, s.DB); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	gin.SetMode(gin.ReleaseMode)
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	if err := run(os.Args[1:]); err != nil {
		slog.Error("服务退出", "error", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) > 1 || len(args) == 1 && args[0] != "migrate" {
		return errors.New("可用命令为 yechuan 或 yechuan migrate")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := database()
	if err != nil {
		return err
	}
	pool, err := db.DB()
	if err != nil {
		return err
	}
	defer pool.Close()
	store := readinessStore{demo.Store{DB: db}}
	if len(args) == 1 {
		migrateCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		if err := team.CheckSpaceSchema(migrateCtx, db); err != nil {
			return err
		}
		if err := store.Migrate(migrateCtx, os.Getenv("YECHUAN_SEED_DEMO") == "true"); err != nil {
			return errors.New("MySQL 迁移失败，请检查连接、授权和示例表结构")
		}
		for _, step := range []func(context.Context, *gorm.DB) error{core.Migrate, team.Migrate, library.Migrate, comments.Migrate, share.Migrate, transfer.Migrate, storage.Migrate, aiadmin.Migrate, connector.Migrate, connector.MigrateEvents} {
			if err := step(migrateCtx, db); err != nil {
				return errors.New("团队文档迁移失败，请检查数据库权限和表结构")
			}
		}
		slog.Info("MySQL 迁移完成")
		return nil
	}
	startCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	err = store.Ready(startCtx)
	cancel()
	if err != nil {
		return errors.New("MySQL 未就绪，请检查连接并确认已运行 yechuan migrate")
	}
	files, err := fileStorage()
	if err != nil {
		return err
	}
	checkCtx, checkCancel := context.WithTimeout(ctx, 5*time.Second)
	err = files.Check(checkCtx, db)
	checkCancel()
	if err != nil {
		return errors.New("文件存储配置读取失败，请核对数据库和原 YECHUAN_STORAGE_KEY")
	}
	host := envOr("HOST", "127.0.0.1")
	port := envOr("PORT", "4180")
	root := envOr("WEB_ROOT", "dist")
	srv := &http.Server{Addr: net.JoinHostPort(host, port), Handler: httpapi.New(os.DirFS(root), store, httpapi.Team(db, files)), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	workerCtx, stopWorker := context.WithCancel(ctx)
	workerDone := make(chan struct{})
	go connector.Cleanup(workerCtx, db)
	go func() {
		defer close(workerDone)
		files.RunMigrations(workerCtx, db)
	}()
	defer func() { stopWorker(); <-workerDone }()
	done := make(chan error, 1)
	go func() {
		slog.Info("页川启动", "addr", srv.Addr)
		done <- srv.ListenAndServe()
	}()
	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		timeout, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(timeout)
	}
}
