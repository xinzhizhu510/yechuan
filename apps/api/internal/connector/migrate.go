package connector

import (
	"context"
	"encoding/json"

	"gorm.io/gorm"
)

// Migrate 仅供独立迁移命令使用。首次安装和升级都默认关闭外部接入。
func Migrate(ctx context.Context, db *gorm.DB) error {
	for _, statement := range []string{
		`CREATE TABLE IF NOT EXISTS connector_policy(
 scope_id CHAR(32) PRIMARY KEY,version INT UNSIGNED NOT NULL,settings JSON NOT NULL
 ) ENGINE=InnoDB DEFAULT CHARSET=ascii COLLATE=ascii_bin`,
		`CREATE TABLE IF NOT EXISTS connector_grants(
 id CHAR(32) PRIMARY KEY,user_id CHAR(32) NOT NULL,token_hash BINARY(32) NULL UNIQUE,
 settings JSON NOT NULL,version INT UNSIGNED NOT NULL,
 paused BOOLEAN NOT NULL DEFAULT FALSE,verified BOOLEAN NOT NULL DEFAULT FALSE,
 expires_at DATETIME(6) NOT NULL,last_used_at DATETIME(6),
 rate_minute BIGINT UNSIGNED NOT NULL DEFAULT 0,rate_calls INT UNSIGNED NOT NULL DEFAULT 0,
 rate_writes INT UNSIGNED NOT NULL DEFAULT 0,
 INDEX by_user(user_id,id)
 ) ENGINE=InnoDB DEFAULT CHARSET=ascii COLLATE=ascii_bin`,
		`CREATE TABLE IF NOT EXISTS connector_templates(
 id CHAR(32) PRIMARY KEY,user_id CHAR(32) NOT NULL,settings JSON NOT NULL,
 INDEX by_user(user_id,id)
 ) ENGINE=InnoDB DEFAULT CHARSET=ascii COLLATE=ascii_bin`,
		`CREATE TABLE IF NOT EXISTS connector_limits(
 user_id CHAR(32) PRIMARY KEY
 ) ENGINE=InnoDB DEFAULT CHARSET=ascii COLLATE=ascii_bin`,
	} {
		if err := db.WithContext(ctx).Exec(statement).Error; err != nil {
			return err
		}
	}
	settings, err := json.Marshal(initialGrantPolicy())
	if err != nil {
		return err
	}
	if err = db.WithContext(ctx).Exec("INSERT INTO connector_policy(scope_id,version,settings) VALUES('platform',1,?) ON DUPLICATE KEY UPDATE scope_id=scope_id", string(settings)).Error; err != nil {
		return err
	}
	return Ready(ctx, db)
}

func Ready(ctx context.Context, db *gorm.DB) error {
	rows, err := db.WithContext(ctx).Raw(`SELECT p.scope_id,p.version,p.settings,
 g.id,g.user_id,g.token_hash,g.settings,g.version,g.paused,g.verified,g.expires_at,g.last_used_at,
 g.rate_minute,g.rate_calls,g.rate_writes,t.id,t.user_id,t.settings,l.user_id
 FROM connector_policy p,connector_grants g,connector_templates t,connector_limits l LIMIT 0`).Rows()
	if err != nil {
		return err
	}
	if err = rows.Close(); err != nil {
		return err
	}
	_, err = readGrantPolicy(ctx, db, "platform", "")
	return err
}
