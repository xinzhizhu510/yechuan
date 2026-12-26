// Package library 管理文集内的目录、文档及其各版本快照。
package library

import (
	"context"

	"gorm.io/gorm"
)

var schema = []string{
	`CREATE TABLE IF NOT EXISTS nodes (
  id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
  book_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  parent_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  kind ENUM('folder','doc') NOT NULL,
  position INT UNSIGNED NOT NULL,
  version INT UNSIGNED NOT NULL,
  published INT UNSIGNED NOT NULL DEFAULT 0,
  pending INT UNSIGNED NOT NULL DEFAULT 0,
  withdrawn BOOLEAN NOT NULL DEFAULT FALSE,
  trash_root CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
  INDEX by_position(book_id,position,id),
  INDEX by_deletion(book_id,trash_root),
  FOREIGN KEY (book_id) REFERENCES books(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	`CREATE TABLE IF NOT EXISTS node_versions (
  node_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  version INT UNSIGNED NOT NULL,
  title VARCHAR(255) NOT NULL,
  body MEDIUMTEXT NOT NULL,
  author_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  PRIMARY KEY(node_id,version),
  FOREIGN KEY (node_id) REFERENCES nodes(id),
  FOREIGN KEY (author_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	`CREATE TABLE IF NOT EXISTS node_stars (
  user_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  node_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  PRIMARY KEY(user_id,node_id),
  FOREIGN KEY (user_id) REFERENCES users(id),
  FOREIGN KEY (node_id) REFERENCES nodes(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	`CREATE TABLE IF NOT EXISTS assets (
  id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
  node_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  author_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  name VARCHAR(255) NOT NULL,
  media_type VARCHAR(64) NOT NULL,
  content MEDIUMBLOB NOT NULL,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  FOREIGN KEY (node_id) REFERENCES nodes(id),
  FOREIGN KEY (author_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	`CREATE TABLE IF NOT EXISTS version_assets (
  node_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  version INT UNSIGNED NOT NULL,
  asset_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  PRIMARY KEY(node_id,version,asset_id),
  INDEX by_asset(asset_id,node_id,version),
  FOREIGN KEY (node_id,version) REFERENCES node_versions(node_id,version),
  FOREIGN KEY (asset_id) REFERENCES assets(id)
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
	rows, err := db.WithContext(ctx).Raw(`SELECT n.book_id,n.parent_id,n.kind,n.position,n.version,n.published,n.pending,n.withdrawn,n.trash_root,v.title,v.body,v.author_id,v.created_at,s.user_id,
a.node_id,a.author_id,a.name,a.media_type,a.content,a.created_at
FROM nodes n JOIN node_versions v ON v.node_id=n.id AND v.version=n.version JOIN node_stars s ON s.node_id=n.id
JOIN version_assets r ON r.node_id=v.node_id AND r.version=v.version JOIN assets a ON a.id=r.asset_id LIMIT 0`).Rows()
	if err != nil {
		return err
	}
	return rows.Close()
}
