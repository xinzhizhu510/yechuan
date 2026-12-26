package team

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	"yechuan/internal/core"
	"yechuan/internal/storage"
)

func describeStorage(s storage.Settings) storageResponse {
	source := "environment"
	if s.Version != 0 {
		source = "admin"
	}
	bucket, region := s.DisplayLocation()
	return storageResponse{
		Version: s.Version, Source: source, Driver: s.Config.Driver,
		Bucket: bucket, Region: region, Prefix: strings.TrimSuffix(s.Config.Prefix, "/"),
		CredentialsSet: s.CredentialsSet(), HasSessionToken: s.CredentialsSet() && s.Config.SessionToken != "",
		LocationLocked: s.LocationLocked,
	}
}

func storageProblem(err error) error {
	switch {
	case errors.Is(err, storage.ErrMigrationBusy):
		return core.Error(409, "migration_busy", err.Error())
	case errors.Is(err, storage.ErrSettingsConflict):
		return core.Error(409, "storage_conflict", err.Error())
	case errors.Is(err, storage.ErrLocationLocked):
		return core.Error(409, "storage_location_locked", err.Error())
	case errors.Is(err, storage.ErrProbeWrite):
		return core.Error(503, "cos_write_failed", err.Error())
	case errors.Is(err, storage.ErrProbeRead):
		return core.Error(503, "cos_read_failed", err.Error())
	case errors.Is(err, storage.ErrProbeCleanup):
		return core.Error(503, "cos_cleanup_failed", err.Error())
	default:
		return err
	}
}

func invalidStorage(message string) error {
	return core.Error(400, "invalid_storage", message)
}

// 切回 MySQL 仅改变新写入目标。旧云文件仍通过原凭据和各自的完整对象键读取。
func (in storageRequest) candidate(s storage.Settings, test bool) (storage.Config, error) {
	var empty storage.Config
	if in.Version == nil {
		return empty, invalidStorage("缺少存储配置版本")
	}
	if *in.Version != s.Version {
		return empty, storage.ErrSettingsConflict
	}
	cfg := s.Config
	cfg.Driver = in.Driver
	replace := in.SecretID != "" || in.SecretKey != "" || in.SessionToken != ""
	if in.Driver == "mysql" && !test {
		if replace || in.Bucket != "" || in.Region != "" || in.Prefix != "" {
			return empty, invalidStorage("切回 MySQL 时无需提交 COS 字段")
		}
		return cfg, nil
	}
	if in.Driver != "cos" {
		return empty, invalidStorage("请选择有效的文件存储方式")
	}
	cfg.Bucket = in.Bucket
	cfg.Region = in.Region
	cfg.Prefix = in.Prefix
	cfg = cfg.Normalized()
	if err := s.CheckLocation(cfg); err != nil {
		return empty, err
	}
	if replace {
		// 新密钥不继承旧令牌，避免临时凭据与另一组永久密钥混用。
		cfg.SecretID, cfg.SecretKey, cfg.SessionToken = in.SecretID, in.SecretKey, in.SessionToken
	} else if !s.CredentialsSet() {
		return empty, invalidStorage("请填写 COS 访问凭据")
	}
	if !cfg.CredentialsSet() {
		return empty, invalidStorage("请同时填写 SecretId 和 SecretKey")
	}
	return cfg, nil
}

func changeStorage(ctx context.Context, tx *gorm.DB, files *storage.Manager, user core.User, in storageRequest, test bool) (any, error) {
	if !user.Admin {
		return nil, forbidden()
	}
	s, err := files.Settings(ctx, tx)
	if err != nil {
		return nil, err
	}
	cfg, err := in.candidate(s, test)
	if err != nil {
		return nil, storageProblem(err)
	}
	if cfg.Driver == "cos" {
		target, err := cfg.Open()
		if err != nil {
			return nil, invalidStorage(err.Error())
		}
		// 保存始终验证最终输入，不能复用其它账号或已经编辑过的测试结果。
		if err := target.Probe(ctx); err != nil {
			return nil, storageProblem(err)
		}
	}
	if test {
		if err := core.Audit(ctx, tx, user.ID, "storage.test", "", "cos"); err != nil {
			return nil, err
		}
		return storageTestResult{OK: true}, nil
	}
	saved, err := files.Apply(ctx, tx, s.Version, cfg)
	if err != nil {
		return nil, storageProblem(err)
	}
	if err := core.Audit(ctx, tx, user.ID, "storage.update", "", cfg.Driver); err != nil {
		return nil, err
	}
	return describeStorage(saved), nil
}
