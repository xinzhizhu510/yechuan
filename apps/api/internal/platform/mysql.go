// Package platform 组装服务共用的基础设施。
package platform

import (
	"errors"
	"time"

	"github.com/go-sql-driver/mysql"
	gormmysql "gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// OpenMySQL 不执行建表或样例写入。GORM 的 SQL 日志可能包含令牌摘要和文档正文，
// 请求失败统一由接口层记录请求号和数据库错误编号。
func OpenMySQL(cfg *mysql.Config) (*gorm.DB, error) {
	db, err := gorm.Open(gormmysql.Open(cfg.FormatDSN()), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, errors.New("MySQL 连接失败，请检查连接配置和授权")
	}
	pool, err := db.DB()
	if err != nil {
		return nil, err
	}
	pool.SetMaxOpenConns(10)
	pool.SetMaxIdleConns(3)
	pool.SetConnMaxLifetime(3 * time.Minute)
	return db, nil
}
