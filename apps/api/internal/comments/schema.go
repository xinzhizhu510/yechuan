// Package comments 管理文档讨论。评论始终绑定发起时的快照及可见范围。
package comments

import (
	"context"

	"gorm.io/gorm"
)

// 不向文档正文或版本记录追加评论。发布、恢复和复制文档不会改变已有讨论的可见范围。
var schema = []string{
	`CREATE TABLE IF NOT EXISTS comment_threads (
        id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
        node_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
        document_version INT UNSIGNED NOT NULL,
        scope ENUM('internal','published') NOT NULL,
        author_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
        content VARCHAR(2000) NOT NULL,
        anchor_start INT UNSIGNED NULL,
        anchor_end INT UNSIGNED NULL,
        quote_text VARCHAR(500) NOT NULL DEFAULT '',
        state ENUM('open','resolved') NOT NULL,
        version INT UNSIGNED NOT NULL,
        reply_count INT UNSIGNED NOT NULL DEFAULT 0,
        created_at DATETIME(6) NOT NULL,
        updated_at DATETIME(6) NOT NULL,
        resolved_by CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NULL,
        resolved_at DATETIME(6) NULL,
        CHECK ((anchor_start IS NULL AND anchor_end IS NULL AND CHAR_LENGTH(quote_text)=0)
            OR (anchor_start IS NOT NULL AND anchor_end IS NOT NULL AND anchor_end>anchor_start AND CHAR_LENGTH(quote_text)>0)),
        CHECK ((state='open' AND resolved_by IS NULL AND resolved_at IS NULL)
            OR (state='resolved' AND resolved_by IS NOT NULL AND resolved_at IS NOT NULL)),
        INDEX by_activity(node_id,updated_at,id),
        INDEX by_snapshot(node_id,document_version,scope,updated_at,id),
        FOREIGN KEY(node_id,document_version) REFERENCES node_versions(node_id,version),
        FOREIGN KEY(author_id) REFERENCES users(id),
        FOREIGN KEY(resolved_by) REFERENCES users(id)
    ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	`CREATE TABLE IF NOT EXISTS comment_replies (
        id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
        thread_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
        author_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
        content VARCHAR(2000) NOT NULL,
        created_at DATETIME(6) NOT NULL,
        INDEX by_thread(thread_id,created_at,id),
        FOREIGN KEY(thread_id) REFERENCES comment_threads(id),
        FOREIGN KEY(author_id) REFERENCES users(id)
    ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
}

func Migrate(ctx context.Context, db *gorm.DB) error {
	for _, statement := range schema {
		if err := db.WithContext(ctx).Exec(statement).Error; err != nil {
			return err
		}
	}
	return Ready(ctx, db)
}

func Ready(ctx context.Context, db *gorm.DB) error {
	rows, err := db.WithContext(ctx).Raw(`SELECT t.id,t.node_id,t.document_version,t.scope,t.author_id,t.content,
        t.anchor_start,t.anchor_end,t.quote_text,t.state,t.version,t.reply_count,t.created_at,t.updated_at,t.resolved_by,t.resolved_at,
        r.id,r.thread_id,r.author_id,r.content,r.created_at FROM comment_threads t JOIN comment_replies r ON r.thread_id=t.id LIMIT 0`).Rows()
	if err != nil {
		return err
	}
	return rows.Close()
}
