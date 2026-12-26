package main

import (
	"context"
	"log/slog"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/gin-gonic/gin"

	"yechuan/internal/aiprovider"
	"yechuan/internal/demo"
	"yechuan/internal/httpapi"
)

// 只替换模型边界。账号、权限、配额、版本、附件、事务及事件流都走真实 HTTP 与 MySQL。
type smokeModel struct{ t *testing.T }

func (m smokeModel) Complete(ctx context.Context, cfg aiprovider.Config, req aiprovider.Request, emit func(string) error) (aiprovider.Result, error) {
	if cfg.APIKey != "only-test-key-"+cfg.Model || cfg.Endpoint != "https://"+cfg.Model+".example.com/v1" {
		m.t.Error("模型配置未按空间隔离")
	}
	if strings.Contains(req.Prompt, "不应发送") || strings.Contains(req.Prompt, "/assets/") {
		m.t.Error("不应发送受保护内容")
	}
	if strings.Contains(req.Prompt, "mask-test-secret") || strings.Contains(req.System, "mask-test-secret") {
		m.t.Error("未脱敏的正文或指令被发送到模型")
	}
	text := "摘要内容"
	switch {
	case req.Prompt == "请只回复 OK。":
		text = "OK"
	case strings.Contains(req.Prompt, "无效排版"):
		text = `{"edits":[{"id":1,"style":"delete"}]}`
	case strings.Contains(req.System, "排版指令") && strings.Contains(req.Prompt, "按默认排版"):
		text = `{"edits":[]}`
	case strings.Contains(req.System, "排版指令"):
		text = `{"edits":[{"id":1,"style":"h2"},{"id":2,"style":"bullet"}]}`
	case strings.Contains(req.System, "拟定"):
		text = `{"titles":["第一种","第二种","第三种"]}`
	case strings.Contains(req.System, "只输出 JSON"):
		text = `{"title":"新文章","summary":"新导语","body":"## 新小节"}`
	case strings.Contains(req.System, "只输出可编辑"):
		text = "## 提纲"
	case strings.Contains(req.System, "仅改写"):
		text = "改写后的段落"
	case strings.Contains(req.System, "从光标处续写"):
		text = "接下来的内容"
	}
	if emit != nil {
		if err := emit(text); err != nil {
			return aiprovider.Result{}, err
		}
	}
	if strings.Contains(req.Prompt, "慢请求") {
		select {
		case <-ctx.Done():
			return aiprovider.Result{}, ctx.Err()
		case <-time.After(1200 * time.Millisecond):
		}
	}
	return aiprovider.Result{Text: text, Usage: aiprovider.Usage{Known: true, InputTokens: 10, OutputTokens: 4}}, nil
}

func TestAISmoke(t *testing.T) {
	if os.Getenv("YECHUAN_AI_SMOKE") != "1" {
		t.Skip("由 make smoke 在独立 MySQL 库中执行")
	}
	if os.Getenv("MYSQL_DATABASE") != "ai_test" || os.Getenv("MYSQL_HOST") != "127.0.0.1" || os.Getenv("MYSQL_PORT") == "" || os.Getenv("SMOKE_PASSWORD") == "" {
		t.Fatal("需要独立的测试配置")
	}
	db, err := database()
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store := readinessStore{demo.Store{DB: db}}
	if err = store.Ready(t.Context()); err != nil {
		t.Fatal(err)
	}
	files, err := fileStorage()
	if err != nil {
		t.Fatal(err)
	}
	previous, mode := slog.Default(), gin.Mode()
	slog.SetDefault(slog.New(slog.DiscardHandler))
	gin.SetMode(gin.ReleaseMode)
	defer func() { slog.SetDefault(previous); gin.SetMode(mode) }()
	srv := httptest.NewServer(httpapi.New(fstest.MapFS{}, store, httpapi.TeamWithAI(db, files, smokeModel{t})))
	defer srv.Close()
	cmd := exec.CommandContext(t.Context(), "node", "../../../../scripts/ai-smoke.mjs", srv.URL)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "SMOKE_PASSWORD=" + os.Getenv("SMOKE_PASSWORD"), "YECHUAN_SETUP_CODE=" + os.Getenv("YECHUAN_SETUP_CODE")}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("写作集成验证失败 %v\n%s", err, out)
	}
	for _, q := range []string{
		"SELECT COUNT(*)=2 FROM ai_settings WHERE sealed_key IS NOT NULL AND LOCATE('only-test-key-',sealed_key)=0",
		"SELECT COUNT(*)=0 FROM ai_calls WHERE status='running' OR request_id=''",
		"SELECT COUNT(*)>0 FROM ai_calls WHERE status='ai_cancelled'",
		"SELECT COUNT(*)>0 FROM ai_calls WHERE status='success' AND input_tokens=10 AND output_tokens=4",
		"SELECT COUNT(*)>0 FROM audit_log WHERE action='ai.format'",
	} {
		var ok bool
		if err = db.WithContext(t.Context()).Raw(q).Scan(&ok).Error; err != nil || !ok {
			t.Fatalf("用量、凭据或审计异常 %s %v", q, err)
		}
	}
}
