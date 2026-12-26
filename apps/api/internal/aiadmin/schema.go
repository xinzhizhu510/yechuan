// Package aiadmin 管理 AI 模型凭据、使用策略与额度。只在独立迁移命令中初始化表。
package aiadmin

import (
	"context"

	"gorm.io/gorm"
)

func Migrate(ctx context.Context, db *gorm.DB) error {
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS ai_policy (
 singleton TINYINT UNSIGNED PRIMARY KEY,
 enabled BOOLEAN NOT NULL DEFAULT FALSE,
 daily_limit INT UNSIGNED NOT NULL DEFAULT 0,
 monthly_limit INT UNSIGNED NOT NULL DEFAULT 0,
 concurrency INT UNSIGNED NOT NULL DEFAULT 4,
 version INT UNSIGNED NOT NULL DEFAULT 1
 ) ENGINE=InnoDB`,
		`INSERT INTO ai_policy(singleton) VALUES(1) ON DUPLICATE KEY UPDATE singleton=1`,
		`CREATE TABLE IF NOT EXISTS ai_settings (
 space_id CHAR(32) PRIMARY KEY,
 enabled BOOLEAN NOT NULL,
 endpoint VARCHAR(1024) NOT NULL,
 model VARCHAR(128) NOT NULL,
 sealed_key BLOB,
 daily_limit INT UNSIGNED NOT NULL,
 monthly_limit INT UNSIGNED NOT NULL,
 version INT UNSIGNED NOT NULL
 ) ENGINE=InnoDB DEFAULT CHARSET=ascii COLLATE=ascii_bin`,
		`CREATE TABLE IF NOT EXISTS ai_restrictions (
 space_id CHAR(32) NOT NULL,
 kind ENUM('member','book') NOT NULL,
 target_id CHAR(32) NOT NULL,
 enabled BOOLEAN NOT NULL,
 version INT UNSIGNED NOT NULL,
 PRIMARY KEY(space_id,kind,target_id)
 ) ENGINE=InnoDB DEFAULT CHARSET=ascii COLLATE=ascii_bin`,
		`CREATE TABLE IF NOT EXISTS ai_calls (
 id CHAR(32) PRIMARY KEY,
 request_id CHAR(24) NOT NULL,
 user_id CHAR(32) NOT NULL,
 space_id CHAR(32) NOT NULL,
 action VARCHAR(48) NOT NULL,
 model VARCHAR(128) NOT NULL,
 status VARCHAR(64) NOT NULL,
 started_at DATETIME(6) NOT NULL,
 duration_ms BIGINT UNSIGNED,
 input_tokens BIGINT UNSIGNED,
 output_tokens BIGINT UNSIGNED,
 INDEX by_status(status,started_at),
 INDEX by_start(started_at,id),
 INDEX by_space(space_id,started_at,id),
 INDEX by_actor(space_id,user_id,started_at,id)
 ) ENGINE=InnoDB DEFAULT CHARSET=ascii COLLATE=ascii_bin`,
	} {
		if err := db.WithContext(ctx).Exec(q).Error; err != nil {
			return err
		}
	}
	return Ready(ctx, db)
}

func Ready(ctx context.Context, db *gorm.DB) error {
	rows, err := db.WithContext(ctx).Raw(`SELECT p.enabled,p.daily_limit,p.monthly_limit,p.concurrency,p.version,
 s.space_id,s.enabled,s.endpoint,s.model,s.sealed_key,s.daily_limit,s.monthly_limit,s.version,
 r.space_id,r.kind,r.target_id,r.enabled,r.version,
 c.id,c.request_id,c.user_id,c.space_id,c.action,c.model,c.status,c.started_at,c.duration_ms,c.input_tokens,c.output_tokens
 FROM ai_policy p,ai_settings s,ai_restrictions r,ai_calls c LIMIT 0`).Rows()
	if err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	_, err = loadPolicy(ctx, db, false)
	return err
}
