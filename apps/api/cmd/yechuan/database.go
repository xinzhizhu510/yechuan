package main

import (
	"errors"
	"net"
	"os"
	"strconv"
	"time"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"

	"yechuan/internal/platform"
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func databaseConfig() (*mysql.Config, error) {
	port := envOr("MYSQL_PORT", "3306")
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 {
		return nil, errors.New("MYSQL_PORT 需为 1 至 65535 之间的整数")
	}
	cfg := mysql.NewConfig()
	cfg.User = envOr("MYSQL_USER", "yechuan")
	cfg.Passwd = os.Getenv("MYSQL_PASSWORD")
	if cfg.Passwd == "" {
		return nil, errors.New("请设置 MYSQL_PASSWORD")
	}
	cfg.ParseTime = true
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(envOr("MYSQL_HOST", "127.0.0.1"), port)
	cfg.DBName = envOr("MYSQL_DATABASE", "yechuan")
	cfg.Timeout = 3 * time.Second
	cfg.ReadTimeout = 10 * time.Second
	cfg.WriteTimeout = 10 * time.Second
	if err := cfg.Apply(mysql.Charset("utf8mb4", "")); err != nil {
		return nil, err
	}
	return cfg, nil
}

func database() (*gorm.DB, error) {
	cfg, err := databaseConfig()
	if err != nil {
		return nil, err
	}
	return platform.OpenMySQL(cfg)
}
