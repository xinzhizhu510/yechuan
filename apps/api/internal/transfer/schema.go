// Package transfer 负责新建私有文集的导入、迁移记录与可移植的 Markdown 文集包。
package transfer

import (
	"context"
	"gorm.io/gorm"
)

func Migrate(ctx context.Context, db *gorm.DB) error {
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS book_imports (
    book_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
    user_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    report MEDIUMBLOB NOT NULL,
    FOREIGN KEY(book_id) REFERENCES books(id),
    FOREIGN KEY(user_id) REFERENCES users(id)
  ) ENGINE=InnoDB`,
		`CREATE TABLE IF NOT EXISTS book_import_parts (
    book_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    part_number SMALLINT UNSIGNED NOT NULL,
    content MEDIUMBLOB NOT NULL,
    PRIMARY KEY(book_id,part_number),
    FOREIGN KEY(book_id) REFERENCES book_imports(book_id)
  ) ENGINE=InnoDB`,
	} {
		if err := db.WithContext(ctx).Exec(q).Error; err != nil {
			return err
		}
	}
	return Ready(ctx, db)
}
func Ready(ctx context.Context, db *gorm.DB) error {
	rows, err := db.WithContext(ctx).Raw("SELECT i.book_id,i.user_id,i.report,p.book_id,p.part_number,p.content FROM book_imports i,book_import_parts p LIMIT 0").Rows()
	if err != nil {
		return err
	}
	return rows.Close()
}
