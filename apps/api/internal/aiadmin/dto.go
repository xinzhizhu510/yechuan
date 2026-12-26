package aiadmin

import "time"

type policyInput struct {
	Version      *uint32 `json:"version"`
	Enabled      *bool   `json:"enabled"`
	DailyLimit   *int    `json:"dailyLimit"`
	MonthlyLimit *int    `json:"monthlyLimit"`
	Concurrency  *int    `json:"concurrency"`
}

type policyView struct {
	Enabled      bool   `json:"enabled" gorm:"column:enabled"`
	DailyLimit   int    `json:"dailyLimit" gorm:"column:daily_limit"`
	MonthlyLimit int    `json:"monthlyLimit" gorm:"column:monthly_limit"`
	Concurrency  int    `json:"concurrency" gorm:"column:concurrency"`
	Version      uint32 `json:"version" gorm:"column:version"`
}

type settingsInput struct {
	Version      *uint32 `json:"version"`
	Enabled      *bool   `json:"enabled"`
	Endpoint     *string `json:"endpoint"`
	Model        *string `json:"model"`
	APIKey       string  `json:"apiKey"`
	ClearKey     bool    `json:"clearKey"`
	DailyLimit   *int    `json:"dailyLimit"`
	MonthlyLimit *int    `json:"monthlyLimit"`
}

type settingsView struct {
	SpaceID         string `json:"spaceId"`
	Enabled         bool   `json:"enabled"`
	Endpoint        string `json:"endpoint"`
	Model           string `json:"model"`
	KeyConfigured   bool   `json:"keyConfigured"`
	DailyLimit      int    `json:"dailyLimit"`
	MonthlyLimit    int    `json:"monthlyLimit"`
	Version         uint32 `json:"version"`
	PlatformEnabled bool   `json:"platformEnabled"`
}

type restrictionInput struct {
	Enabled *bool   `json:"enabled"`
	Version *uint32 `json:"version"`
}

type restrictionView struct {
	Enabled bool   `json:"enabled"`
	Version uint32 `json:"version"`
}

type testInput struct {
	Version *uint32 `json:"version"`
}
type testView struct {
	Host       string `json:"host"`
	Model      string `json:"model"`
	DurationMS int64  `json:"durationMs"`
	Success    bool   `json:"success"`
}

// Available 是供作者确认服务去向的最小信息，禁止返回密钥、路径和其他空间的设置。
type Available struct {
	Enabled  bool   `json:"enabled"`
	Revision string `json:"revision"`
	Model    string `json:"model"`
	Host     string `json:"host"`
	Reason   string `json:"reason,omitempty"`
}

type callView struct {
	ID           string    `json:"id" gorm:"column:id"`
	RequestID    string    `json:"requestId" gorm:"column:request_id"`
	UserID       string    `json:"userId" gorm:"column:user_id"`
	SpaceID      string    `json:"spaceId" gorm:"column:space_id"`
	Action       string    `json:"action" gorm:"column:action"`
	Model        string    `json:"model" gorm:"column:model"`
	Status       string    `json:"status" gorm:"column:status"`
	StartedAt    time.Time `json:"startedAt" gorm:"column:started_at"`
	DurationMS   *int64    `json:"durationMs" gorm:"column:duration_ms"`
	InputTokens  *int      `json:"inputTokens" gorm:"column:input_tokens"`
	OutputTokens *int      `json:"outputTokens" gorm:"column:output_tokens"`
}

type usageView struct {
	Items        []callView `json:"items"`
	Page         int        `json:"page"`
	PageSize     int        `json:"pageSize"`
	Total        int64      `json:"total"`
	Today        int64      `json:"today"`
	Month        int64      `json:"month"`
	Unknown      int64      `json:"unknown"`
	InputTokens  int64      `json:"inputTokens"`
	OutputTokens int64      `json:"outputTokens"`
}
