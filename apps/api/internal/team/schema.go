// Package team 管理工作区身份和文集授权。角色只在所属文集内生效。
package team

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

var schema = []string{
	`CREATE TABLE IF NOT EXISTS team_setup (
  singleton TINYINT PRIMARY KEY
) ENGINE=InnoDB`,
	`CREATE TABLE IF NOT EXISTS users (
  id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
  name VARCHAR(64) COLLATE utf8mb4_0900_as_cs NOT NULL UNIQUE,
  nickname VARCHAR(64) NOT NULL DEFAULT '',
  avatar VARCHAR(16) NOT NULL DEFAULT '',
  disabled BOOLEAN NOT NULL DEFAULT FALSE,
  personal_share BOOLEAN NOT NULL DEFAULT FALSE,
  must_change_password BOOLEAN NOT NULL DEFAULT FALSE,
  recovery_hash BINARY(32) NULL,
  is_admin BOOLEAN NOT NULL,
  can_create BOOLEAN NOT NULL,
  salt BINARY(16) NOT NULL,
  iterations INT NOT NULL,
  password_hash BINARY(32) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	`CREATE TABLE IF NOT EXISTS user_sessions (
  id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL UNIQUE,
  device VARCHAR(120) NOT NULL DEFAULT '',
  started_at DATETIME NOT NULL,
  digest BINARY(32) PRIMARY KEY,
  user_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  expires_at DATETIME NOT NULL,
  INDEX(expires_at),
  FOREIGN KEY(user_id) REFERENCES users(id)
) ENGINE=InnoDB`,
	`CREATE TABLE IF NOT EXISTS books (
  id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
  space_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  INDEX books_space(space_id,deleted,owner_id),
  owner_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  name VARCHAR(120) NOT NULL,
  description VARCHAR(1000) NOT NULL,
  visibility ENUM('private','members','team') NOT NULL,
  review BOOLEAN NOT NULL,
  archived BOOLEAN NOT NULL DEFAULT FALSE,
  deleted BOOLEAN NOT NULL DEFAULT FALSE,
  version INT UNSIGNED NOT NULL DEFAULT 1,
  FOREIGN KEY(owner_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	`CREATE TABLE IF NOT EXISTS book_members (
  book_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  user_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  member_role ENUM('admin','editor','reader') NOT NULL,
  PRIMARY KEY(book_id,user_id),
  FOREIGN KEY(book_id) REFERENCES books(id),
  FOREIGN KEY(user_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	`CREATE TABLE IF NOT EXISTS book_preferences (
  book_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  user_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  group_name VARCHAR(64) NOT NULL,
  pinned BOOLEAN NOT NULL,
  starred BOOLEAN NOT NULL,
  sort_order INT NOT NULL,
  PRIMARY KEY(book_id,user_id),
  FOREIGN KEY(book_id) REFERENCES books(id),
  FOREIGN KEY(user_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	`CREATE TABLE IF NOT EXISTS search_folders (
  id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
  user_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  space_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  name VARCHAR(64) COLLATE utf8mb4_0900_as_cs NOT NULL,
  query_text VARCHAR(256) NOT NULL,
  book_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin,
  version INT UNSIGNED NOT NULL DEFAULT 1,
  slot TINYINT UNSIGNED NOT NULL CHECK(slot BETWEEN 1 AND 30),
  UNIQUE KEY folder_name(user_id,space_id,name),
  UNIQUE KEY folder_slot(user_id,space_id,slot),
  FOREIGN KEY(user_id) REFERENCES users(id),
  FOREIGN KEY(book_id) REFERENCES books(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
}

// CheckSpaceSchema 在任何建表或示例写入前识别旧单团队库。旧授权不能自动解释成多团队授权。
func CheckSpaceSchema(ctx context.Context, db *gorm.DB) error {
	var old int64
	err := db.WithContext(ctx).Raw(`SELECT COUNT(*) FROM information_schema.tables t
 WHERE t.table_schema=DATABASE() AND t.table_name IN ('users','books','search_folders','user_sessions')
 AND NOT EXISTS (SELECT 1 FROM information_schema.columns c
 WHERE c.table_schema=t.table_schema AND c.table_name=t.table_name
 AND c.column_name=CASE t.table_name WHEN 'users' THEN 'personal_share' WHEN 'user_sessions' THEN 'started_at' ELSE 'space_id' END)`).Scan(&old).Error
	if err != nil {
		return errors.New("无法确认 MySQL 空间结构，请核对连接和权限")
	}
	if old > 0 {
		return errors.New("检测到旧版单团队数据库，迁移已停止。请使用新的 Compose 项目名或空数据库，保留旧库备份")
	}
	return nil
}

func Migrate(ctx context.Context, db *gorm.DB) error {
	for _, q := range schema {
		if err := db.WithContext(ctx).Exec(q).Error; err != nil {
			return err
		}
	}
	if err := migrateAccounts(ctx, db); err != nil {
		return err
	}
	if err := migrateSpaces(ctx, db); err != nil {
		return err
	}
	return Ready(ctx, db)
}

func Ready(ctx context.Context, db *gorm.DB) error {
	if err := accountsReady(ctx, db); err != nil {
		return err
	}
	if err := spacesReady(ctx, db); err != nil {
		return err
	}
	rows, err := db.WithContext(ctx).Raw(`SELECT u.nickname,u.avatar,u.disabled,u.personal_share,u.must_change_password,u.recovery_hash,s.id,s.device,s.started_at,b.space_id,f.space_id,t.singleton,u.id,u.name,u.is_admin,u.can_create,u.salt,u.iterations,u.password_hash,
s.digest,s.user_id,s.expires_at,b.id,b.owner_id,b.name,b.description,b.visibility,b.review,b.archived,b.deleted,b.version,
m.book_id,m.user_id,m.member_role,p.book_id,p.user_id,p.group_name,p.pinned,p.starred,p.sort_order,
f.id,f.user_id,f.name,f.query_text,f.book_id,f.version,f.slot
FROM team_setup t,users u,user_sessions s,books b,book_members m,book_preferences p,search_folders f LIMIT 0`).Rows()
	if err != nil {
		return err
	}
	return rows.Close()
}
