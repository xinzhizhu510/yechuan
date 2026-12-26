package main

import (
	"os"

	"yechuan/internal/storage"
)

// 环境变量为首次保存前的初始值。主密钥只交给 app，禁止写入数据库或从 API 返回。
func fileStorage() (*storage.Manager, error) {
	return storage.NewManager(storage.Config{
		Driver:       envOr("YECHUAN_STORAGE_DRIVER", "mysql"),
		Bucket:       os.Getenv("YECHUAN_COS_BUCKET"),
		Region:       os.Getenv("YECHUAN_COS_REGION"),
		Prefix:       envOr("YECHUAN_COS_PREFIX", "yechuan"),
		SecretID:     os.Getenv("YECHUAN_COS_SECRET_ID"),
		SecretKey:    os.Getenv("YECHUAN_COS_SECRET_KEY"),
		SessionToken: os.Getenv("YECHUAN_COS_SESSION_TOKEN"),
	}, os.Getenv("YECHUAN_STORAGE_KEY"))
}
