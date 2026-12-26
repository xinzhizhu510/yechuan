package storage

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type settingsRecord struct {
	Singleton uint8  `gorm:"column:singleton;primaryKey;autoIncrement:false"`
	Version   uint32 `gorm:"column:version"`
	Sealed    []byte `gorm:"column:sealed_config"`
}

func (settingsRecord) TableName() string { return "storage_settings" }

func (m *Manager) load(ctx context.Context, tx *gorm.DB, lock string) (Settings, error) {
	if m == nil {
		return Settings{}, ErrUnavailable
	}
	q := tx.WithContext(ctx)
	if lock != "" {
		q = q.Clauses(clause.Locking{Strength: lock})
	}
	var row settingsRecord
	if err := q.Where("singleton = 1").Take(&row).Error; err != nil {
		return Settings{}, err
	}
	cfg, err := m.decode(row)
	return Settings{Config: cfg, Version: row.Version}, err
}

// 上传持有配置行共享锁直到业务事务提交。切换桶时等待在途写入，再检查是否已有云文件。
func (m *Manager) resolve(ctx context.Context, tx *gorm.DB, write bool) (Store, error) {
	lock := ""
	if write {
		lock = "SHARE"
	}
	settings, err := m.load(ctx, tx, lock)
	if err != nil {
		return Store{}, err
	}
	store, err := settings.Config.Open()
	if err != nil {
		return Store{}, ErrUnavailable
	}
	return store, nil
}

func (m *Manager) Check(ctx context.Context, db *gorm.DB) error {
	_, err := m.resolve(ctx, db, false)
	return err
}

func (m *Manager) Settings(ctx context.Context, tx *gorm.DB) (Settings, error) {
	return m.settings(ctx, tx, "")
}

func (m *Manager) settings(ctx context.Context, tx *gorm.DB, lock string) (Settings, error) {
	s, err := m.load(ctx, tx, lock)
	if err != nil {
		return Settings{}, err
	}
	var location object
	err = tx.WithContext(ctx).Select("bucket,region").Take(&location).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return s, nil
	}
	if err != nil {
		return Settings{}, err
	}
	s.LocationLocked = true
	s.bucket = location.Bucket
	s.region = location.Region
	return s, nil
}

// 网络测试不持有配置行排他锁。测试完成后再次校验版本和实际桶，避免覆盖并发修改。
func (m *Manager) Apply(ctx context.Context, tx *gorm.DB, version uint32, cfg Config) (Settings, error) {
	s, err := m.settings(ctx, tx, "UPDATE")
	if err != nil {
		return Settings{}, err
	}
	if err := ensureIdle(ctx, tx); err != nil {
		return Settings{}, err
	}
	if s.Version != version {
		return Settings{}, ErrSettingsConflict
	}
	if err := s.CheckLocation(cfg); err != nil {
		return Settings{}, err
	}
	if _, err := cfg.Open(); err != nil {
		return Settings{}, err
	}
	data, err := m.encode(cfg, version+1)
	if err != nil {
		return Settings{}, err
	}
	result := tx.WithContext(ctx).Model(&settingsRecord{}).Where("singleton=1 AND version=?", version).
		Updates(map[string]any{"version": version + 1, "sealed_config": data})
	if result.Error != nil {
		return Settings{}, result.Error
	}
	if result.RowsAffected != 1 {
		return Settings{}, ErrSettingsConflict
	}
	s.Version++
	s.Config = cfg
	return s, nil
}
