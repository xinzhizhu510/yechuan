package team

import (
	"time"

	"yechuan/internal/storage"
)

type startMigrationRequest struct {
	Source  string  `json:"source"`
	Target  string  `json:"target"`
	Version *uint32 `json:"version"`
}

type retryMigrationRequest struct {
	Version *uint32 `json:"version"`
}

type migrationCounts struct {
	Assets     int64 `json:"assets"`
	Imports    int64 `json:"imports"`
	TotalFiles int64 `json:"totalFiles"`
	TotalBytes int64 `json:"totalBytes"`
}

type migrationPreview struct {
	migrationCounts
	Source     string `json:"source"`
	Target     string `json:"target"`
	Configured bool   `json:"configured"`
	Version    uint32 `json:"version"`
	ActiveID   string `json:"activeId"`
}

type migrationResponse struct {
	migrationCounts
	ID         string     `json:"id"`
	CreatedBy  string     `json:"createdBy"`
	Source     string     `json:"source"`
	Target     string     `json:"target"`
	Status     string     `json:"status"`
	Version    uint32     `json:"version"`
	RetryOf    string     `json:"retryOf"`
	Succeeded  int64      `json:"succeeded"`
	Failed     int64      `json:"failed"`
	Remaining  int64      `json:"remaining"`
	MovedBytes int64      `json:"movedBytes"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
	FinishedAt *time.Time `json:"finishedAt"`
}

type migrationFailure struct {
	Kind      string `json:"kind"`
	RecordID  string `json:"recordId"`
	SizeBytes int64  `json:"sizeBytes"`
	Code      string `json:"code"`
	Message   string `json:"message"`
}

func countsOf(t storage.MigrationTotals) migrationCounts {
	return migrationCounts{Assets: t.Assets, Imports: t.Imports, TotalFiles: t.TotalFiles, TotalBytes: t.TotalBytes}
}

func describeMigration(job storage.Migration) migrationResponse {
	return migrationResponse{
		migrationCounts: countsOf(job.MigrationTotals), ID: job.ID, CreatedBy: job.CreatedBy, Source: job.Source, Target: job.Target,
		Status: job.Status, Version: job.Version, RetryOf: job.RetryOf, Succeeded: job.Succeeded, Failed: job.Failed,
		Remaining: job.TotalFiles - job.Succeeded - job.Failed, MovedBytes: job.MovedBytes,
		CreatedAt: job.CreatedAt, UpdatedAt: job.UpdatedAt, FinishedAt: job.FinishedAt,
	}
}

func describeFailure(f storage.MigrationFailure) migrationFailure {
	text := "文件迁移未完成，请稍后重试"
	switch f.Code {
	case "file_integrity":
		text = "文件大小、分段或内容校验失败，请核对原件和备份"
	case "source_changed":
		text = "源文件位置或大小已变化，请重新预览"
	case "file_storage_unavailable":
		text = "文件存储不可用，请检查 COS 凭据、权限及网络"
	case "storage_config_changed":
		text = "存储配置已变化，请核实目标后重试"
	}
	return migrationFailure{Kind: f.Kind, RecordID: f.RecordID, SizeBytes: f.Size, Code: f.Code, Message: text}
}
