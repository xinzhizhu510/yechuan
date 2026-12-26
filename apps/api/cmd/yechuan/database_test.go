package main

import "testing"

func TestDatabaseConfig(t *testing.T) {
	for _, name := range []string{"MYSQL_DATABASE", "MYSQL_PORT", "MYSQL_HOST", "MYSQL_USER", "MYSQL_PASSWORD"} {
		t.Setenv(name, "")
	}
	if _, err := databaseConfig(); err == nil {
		t.Fatal("不能为空密码")
	}
	t.Setenv("MYSQL_PASSWORD", "test@:/?&")
	cfg, err := databaseConfig()
	if err != nil || cfg.User != "yechuan" || cfg.DBName != "yechuan" || cfg.Addr != "127.0.0.1:3306" || cfg.Passwd != "test@:/?&" {
		t.Fatal("默认连接配置不正确")
	}
	for _, port := range []string{"0", "-1", "65536", "test"} {
		t.Setenv("MYSQL_PORT", port)
		if _, err := databaseConfig(); err == nil {
			t.Errorf("应拒绝无效端口 %s", port)
		}
	}
	t.Setenv("MYSQL_HOST", "::1")
	t.Setenv("MYSQL_PORT", "3307")
	t.Setenv("MYSQL_USER", "reader")
	t.Setenv("MYSQL_DATABASE", "other")
	cfg, err = databaseConfig()
	if err != nil || cfg.User != "reader" || cfg.DBName != "other" || cfg.Addr != "[::1]:3307" {
		t.Fatal("自定义连接配置不正确")
	}
}
