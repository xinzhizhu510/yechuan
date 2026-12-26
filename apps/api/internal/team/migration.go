package team

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"yechuan/internal/core"
	"yechuan/internal/storage"
)

func migrationProblem(err error) error {
	switch {
	case errors.Is(err, storage.ErrMigrationMissing):
		return core.Error(404, "migration_not_found", storage.ErrMigrationMissing.Error())
	case errors.Is(err, storage.ErrMigrationDirection):
		return core.Error(400, "migration_direction", err.Error())
	case errors.Is(err, storage.ErrMigrationState):
		return core.Error(409, "migration_state", err.Error())
	case errors.Is(err, storage.ErrMigrationConfig):
		return core.Error(409, "migration_unconfigured", err.Error())
	case errors.Is(err, storage.ErrMigrationEmpty):
		return core.Error(409, "migration_empty", err.Error())
	default:
		return storageProblem(err)
	}
}

func enqueueMigration(ctx context.Context, tx *gorm.DB, m *storage.Manager, user core.User, in startMigrationRequest, retryOf string) (migrationResponse, error) {
	var empty migrationResponse
	if !user.Admin {
		return empty, forbidden()
	}
	if in.Version == nil {
		return empty, invalidStorage("缺少存储配置版本")
	}
	job, err := m.StartMigration(ctx, tx, storage.Migration{
		ID: core.ID(), CreatedBy: user.ID, Source: in.Source, Target: in.Target, Version: *in.Version, RetryOf: retryOf,
	})
	if err != nil {
		return empty, migrationProblem(err)
	}
	action := "storage.migration.start"
	if retryOf != "" {
		action = "storage.migration.retry"
	}
	if err := core.Audit(ctx, tx, user.ID, action, "", job.ID); err != nil {
		return empty, err
	}
	return describeMigration(job), nil
}

func cancelMigration(ctx context.Context, tx *gorm.DB, user core.User, id string) (migrationResponse, error) {
	var empty migrationResponse
	if !user.Admin {
		return empty, forbidden()
	}
	job, err := storage.CancelMigration(ctx, tx, id)
	if err != nil {
		return empty, migrationProblem(err)
	}
	if err := core.Audit(ctx, tx, user.ID, "storage.migration.cancel", "", job.ID); err != nil {
		return empty, err
	}
	return describeMigration(job), nil
}

func migrationPage(ctx context.Context, tx *gorm.DB, q listQuery) (pageResponse[migrationResponse], error) {
	jobs, count, err := storage.ListMigrations(ctx, tx, (q.Page-1)*q.Size, q.Size)
	result := pageResponse[migrationResponse]{Items: make([]migrationResponse, 0, len(jobs)), Page: q.Page, PageSize: q.Size, Total: int(count)}
	for _, job := range jobs {
		result.Items = append(result.Items, describeMigration(job))
	}
	return result, err
}

func failurePage(ctx context.Context, tx *gorm.DB, id string, q listQuery) (pageResponse[migrationFailure], error) {
	failures, count, err := storage.ListMigrationFailures(ctx, tx, id, (q.Page-1)*q.Size, q.Size)
	result := pageResponse[migrationFailure]{Items: make([]migrationFailure, 0, len(failures)), Page: q.Page, PageSize: q.Size, Total: int(count)}
	for _, failure := range failures {
		result.Items = append(result.Items, describeFailure(failure))
	}
	return result, migrationProblem(err)
}
