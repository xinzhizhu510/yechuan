package share

import (
	"context"

	"gorm.io/gorm"
)

var schema = []string{
	`CREATE TABLE IF NOT EXISTS share_links (
  id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
  token CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL UNIQUE,
  book_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  node_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
  creator_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  mode ENUM('public','password','members') NOT NULL,
  password_hash BINARY(48) NULL,
  fixed BOOLEAN NOT NULL,
  allow_copy BOOLEAN NOT NULL,
  allow_download BOOLEAN NOT NULL,
  allow_export BOOLEAN NOT NULL,
  revoked BOOLEAN NOT NULL DEFAULT FALSE,
  expires_at DATETIME(6) NULL,
  max_visits INT UNSIGNED NOT NULL DEFAULT 0,
  visits INT UNSIGNED NOT NULL DEFAULT 0,
  created_at DATETIME(6) NOT NULL,
  INDEX by_book(book_id,created_at,id),
  FOREIGN KEY (book_id) REFERENCES books(id),
  FOREIGN KEY (creator_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	`CREATE TABLE IF NOT EXISTS share_versions (
  share_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  node_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  version INT UNSIGNED NOT NULL,
  PRIMARY KEY (share_id,node_id),
  FOREIGN KEY (share_id) REFERENCES share_links(id),
  FOREIGN KEY (node_id,version) REFERENCES node_versions(node_id,version)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	`CREATE TABLE IF NOT EXISTS share_members (
  share_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  user_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  PRIMARY KEY (share_id,user_id),
  FOREIGN KEY (share_id) REFERENCES share_links(id),
  FOREIGN KEY (user_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	`CREATE TABLE IF NOT EXISTS share_visits (
  digest BINARY(32) PRIMARY KEY,
  share_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  user_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
  expires_at DATETIME(6) NOT NULL,
  created_at DATETIME(6) NOT NULL,
  INDEX by_share(share_id,created_at,digest),
  FOREIGN KEY (share_id) REFERENCES share_links(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
}

func Migrate(ctx context.Context, db *gorm.DB) error {
	for _, stmt := range schema {
		if err := db.WithContext(ctx).Exec(stmt).Error; err != nil {
			return err
		}
	}
	return Ready(ctx, db)
}

func Ready(ctx context.Context, db *gorm.DB) error {
	rows, err := db.WithContext(ctx).Raw(`SELECT s.id,s.token,s.book_id,s.node_id,s.creator_id,s.mode,s.password_hash,s.fixed,
 s.allow_copy,s.allow_download,s.allow_export,s.revoked,s.expires_at,s.max_visits,s.visits,s.created_at,
 v.share_id,v.node_id,v.version,m.share_id,m.user_id,a.digest,a.share_id,a.user_id,a.expires_at,a.created_at
 FROM share_links s,share_versions v,share_members m,share_visits a LIMIT 0`).Rows()
	if err != nil {
		return err
	}
	return rows.Close()
}
