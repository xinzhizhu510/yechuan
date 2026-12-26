package team

import (
	"context"

	"gorm.io/gorm"
)

// 个人空间与账号同生命周期，直接用账号 ID；只有团队拥有成员、邀请和交接记录。
var spaceSchema = []string{
	`CREATE TABLE IF NOT EXISTS spaces (
 id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
 code CHAR(10) CHARACTER SET ascii COLLATE ascii_bin NOT NULL UNIQUE,
 name VARCHAR(40) NOT NULL,
 description VARCHAR(200) NOT NULL DEFAULT '',
 icon VARCHAR(4) NOT NULL DEFAULT '',
 owner_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 status ENUM('active','suspended','dissolved') NOT NULL DEFAULT 'active',
 default_create BOOLEAN NOT NULL DEFAULT FALSE,
 allow_codes BOOLEAN NOT NULL DEFAULT TRUE,
 allow_share BOOLEAN NOT NULL DEFAULT FALSE,
 allow_export BOOLEAN NOT NULL DEFAULT TRUE,
 version INT UNSIGNED NOT NULL DEFAULT 1,
 quota BIGINT UNSIGNED NOT NULL DEFAULT 0,
 dissolved_at DATETIME(6),
 restore_requested BOOLEAN NOT NULL DEFAULT FALSE,
 FOREIGN KEY(owner_id) REFERENCES users(id)
 ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	`CREATE TABLE IF NOT EXISTS space_members (
 space_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 user_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 role ENUM('owner','admin','member') NOT NULL,
 status ENUM('active','suspended','removed') NOT NULL DEFAULT 'active',
 can_create BOOLEAN NOT NULL DEFAULT FALSE,
 version INT UNSIGNED NOT NULL DEFAULT 1,
 joined_at DATETIME(6) NOT NULL,
 PRIMARY KEY(space_id,user_id),
 INDEX by_user(user_id,status),
 FOREIGN KEY(space_id) REFERENCES spaces(id),
 FOREIGN KEY(user_id) REFERENCES users(id)
 ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	`CREATE TABLE IF NOT EXISTS space_preferences (
 user_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 space_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 pinned BOOLEAN NOT NULL DEFAULT FALSE,
 is_default BOOLEAN NOT NULL DEFAULT FALSE,
 default_user CHAR(32) CHARACTER SET ascii COLLATE ascii_bin GENERATED ALWAYS AS (IF(is_default,user_id,NULL)) STORED,
 PRIMARY KEY(user_id,space_id),
 UNIQUE KEY one_default(default_user),
 FOREIGN KEY(user_id) REFERENCES users(id)
 ) ENGINE=InnoDB`,
	`CREATE TABLE IF NOT EXISTS space_invites (
 id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
 space_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 actor_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 target_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin,
 digest BINARY(32) NOT NULL UNIQUE,
 kind ENUM('target','review','direct') NOT NULL,
 seats SMALLINT UNSIGNED NOT NULL,
 used SMALLINT UNSIGNED NOT NULL DEFAULT 0, registrations SMALLINT UNSIGNED NOT NULL DEFAULT 0,
 status ENUM('pending','revoked','declined') NOT NULL DEFAULT 'pending',
 expires_at DATETIME(6) NOT NULL,
 created_at DATETIME(6) NOT NULL,
 INDEX by_space(space_id,status,created_at),
 INDEX by_recipient(target_id,status,created_at),
 FOREIGN KEY(space_id) REFERENCES spaces(id),
 FOREIGN KEY(actor_id) REFERENCES users(id),
 FOREIGN KEY(target_id) REFERENCES users(id)
 ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	`CREATE TABLE IF NOT EXISTS space_requests (
 id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
 space_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 user_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 invite_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 reason VARCHAR(200) NOT NULL,
 status ENUM('pending','approved','rejected','withdrawn') NOT NULL DEFAULT 'pending',
 created_at DATETIME(6) NOT NULL,
 INDEX by_member(space_id,user_id,status),
 FOREIGN KEY(space_id) REFERENCES spaces(id),
 FOREIGN KEY(user_id) REFERENCES users(id),
 FOREIGN KEY(invite_id) REFERENCES space_invites(id)
 ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	`CREATE TABLE IF NOT EXISTS space_transfers (
 id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
 space_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 actor_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 target_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 kind ENUM('owner','books') NOT NULL,
 reason VARCHAR(200) NOT NULL,
 status ENUM('pending','accepted','declined','cancelled') NOT NULL DEFAULT 'pending',
 expires_at DATETIME(6) NOT NULL,
 created_at DATETIME(6) NOT NULL,
 INDEX by_space(space_id,status,created_at),
 FOREIGN KEY(space_id) REFERENCES spaces(id),
 FOREIGN KEY(actor_id) REFERENCES users(id),
 FOREIGN KEY(target_id) REFERENCES users(id)
 ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	`CREATE TABLE IF NOT EXISTS space_transfer_books (
 transfer_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 book_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 version INT UNSIGNED NOT NULL,
 owner_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 snapshot BINARY(32) NOT NULL,
 PRIMARY KEY(transfer_id,book_id),
 FOREIGN KEY(transfer_id) REFERENCES space_transfers(id),
 FOREIGN KEY(book_id) REFERENCES books(id),
 FOREIGN KEY(owner_id) REFERENCES users(id)
 ) ENGINE=InnoDB`,
	`CREATE TABLE IF NOT EXISTS space_audit (
 id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
 space_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 actor_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 action VARCHAR(60) NOT NULL,
 target_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 reason VARCHAR(200) NOT NULL DEFAULT '',
 created_at DATETIME(6) NOT NULL,
 INDEX by_space(space_id,created_at),
 FOREIGN KEY(actor_id) REFERENCES users(id)
 ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
}

func migrateSpaces(ctx context.Context, db *gorm.DB) error {
	for _, q := range spaceSchema {
		if err := db.WithContext(ctx).Exec(q).Error; err != nil {
			return err
		}
	}
	return spacesReady(ctx, db)
}

func spacesReady(ctx context.Context, db *gorm.DB) error {
	rows, err := db.WithContext(ctx).Raw(`SELECT s.id,s.code,s.name,s.description,s.icon,s.owner_id,s.status,s.default_create,s.allow_codes,s.allow_share,s.allow_export,s.version,s.quota,s.dissolved_at,s.restore_requested,
 m.user_id,m.space_id,m.role,m.status,m.can_create,m.version,m.joined_at,
 p.user_id,p.space_id,p.pinned,p.is_default,
 i.id,i.space_id,i.actor_id,i.target_id,i.digest,i.kind,i.seats,i.used,i.registrations,i.status,i.expires_at,i.created_at,
 r.id,r.space_id,r.user_id,r.invite_id,r.reason,r.status,r.created_at,
 t.id,t.space_id,t.actor_id,t.target_id,t.kind,t.reason,t.status,t.expires_at,t.created_at,
 b.transfer_id,b.book_id,b.version,b.owner_id,b.snapshot,
 a.id,a.space_id,a.actor_id,a.action,a.target_id,a.reason,a.created_at
 FROM spaces s,space_members m,space_preferences p,space_invites i,space_requests r,space_transfers t,space_transfer_books b,space_audit a LIMIT 0`).Rows()
	if err != nil {
		return err
	}
	return rows.Close()
}
