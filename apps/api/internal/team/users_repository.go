package team

import (
	"context"
	"errors"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"yechuan/internal/core"
)

func duplicate(err error) bool {
	var e *mysql.MySQLError
	return errors.Is(err, gorm.ErrDuplicatedKey) || errors.As(err, &e) && e.Number == 1062
}

func storeUser(ctx context.Context, tx *gorm.DB, u core.User, salt, hash []byte) error {
	return tx.WithContext(ctx).Create(&credential{User: u, Salt: salt, Hash: hash, Rounds: iterations}).Error
}

func lockAccount(ctx context.Context, tx *gorm.DB, id string) (bool, error) {
	var user core.User
	err := tx.WithContext(ctx).Table("users").Select("is_admin").
		Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate}).
		Where("id = ?", id).Take(&user).Error
	return user.Admin, err
}

func setCreatePermission(ctx context.Context, tx *gorm.DB, id string, enabled bool) error {
	return tx.WithContext(ctx).Table("users").Where("id = ?", id).Update("can_create", enabled).Error
}

func findUserID(ctx context.Context, tx *gorm.DB, name string) (string, error) {
	var user core.User
	err := tx.WithContext(ctx).Table("users").Select("id").Where("name = ? AND disabled=0", name).Take(&user).Error
	return user.ID, err
}
