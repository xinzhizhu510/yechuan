package aiprovider

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"yechuan/internal/core"
)

var testConfig = Config{Endpoint: "https://example.com/v1", Model: "model-1", APIKey: "sk-sample-only"}

func assertCode(t *testing.T, err error, code string) {
	t.Helper()
	data, _ := json.Marshal(err)
	var response struct {
		Code string `json:"code"`
	}
	if json.Unmarshal(data, &response) != nil || response.Code != code || strings.Contains(string(data), testConfig.APIKey) || strings.Contains(string(data), "private") {
		t.Fatalf("错误码应为 %s 且不包含敏感文本，实际为 %s", code, data)
	}
}

func TestValidate(t *testing.T) {
	for _, host := range []string{
		"http://example.com/v1", "https://127.0.0.1", "https://127.1", "https://0.0.0.0", "https://[::1]", "https://[::ffff:10.1.2.3]",
		"https://[64:ff9b::a00:1]", "https://[fc00::1]", "https://[fe80::1]", "https://[2002::1]", "https://[2001:db8::1]",
		"https://localhost", "https://test.LOCALhost", "https://x.local", "https://x..test", "https://-a.test", "https://10.10.10.10", "https://169.254.169.254",
		"https://100.64.0.1", "https://192.168.0.1", "https://172.31.8.9", "https://198.18.0.1", "https://192.0.2.1", "https://224.0.0.1",
		"https://example.com:/v1", "https://example.com:0", "https://example.com:65536", "https://private@example.com/v1",
		"https://example.com/v1?private", "https://example.com/v1#private", "https://example.com/../v1", "https://example.com/%2e%2e/v1", "https://example.com/not-chat",
	} {
		cfg := testConfig
		cfg.Endpoint = host
		if err := Validate(cfg); err == nil {
			t.Errorf("应拒绝 %s", host)
		} else {
			assertCode(t, err, "invalid_ai_endpoint")
		}
	}
	for address, want := range map[string]string{
		"https://example.com":                                    "/v1/chat/completions",
		"https://example.com:8443/v1/":                           "/v1/chat/completions",
		"https://example.com/api/v1":                             "/api/v1/chat/completions",
		"https://example.com/v1/chat/completions":                "/v1/chat/completions",
		"https://[2606:4700:4700::1111]/other/chat/completions/": "/other/chat/completions",
	} {
		u, err := completionURL(address)
		if err != nil || u.Path != want {
			t.Errorf("路径解析失败 %s %v %v", address, u, err)
		}
	}
	for _, key := range []string{"", "key\r\nX-Foo: bar", strings.Repeat("a", 4097)} {
		cfg := testConfig
		cfg.APIKey = key
		assertCode(t, Validate(cfg), "invalid_ai_key")
	}
	cfg := testConfig
	cfg.Model = strings.Repeat("a", 129)
	assertCode(t, Validate(cfg), "invalid_ai_model")
	data, _ := json.Marshal(testConfig)
	if strings.Contains(string(data), testConfig.APIKey) {
		t.Fatal("配置不应直接序列化密钥")
	}
}

func TestRejectMixedDNS(t *testing.T) {
	c := New().(*client)
	c.lookup = func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("1.1.1.1"), netip.MustParseAddr("::ffff:127.0.0.1")}, nil
	}
	c.dial = func(context.Context, string, string) (net.Conn, error) {
		t.Error("禁止连接混合解析地址")
		return nil, errors.New("dial")
	}
	_, err := Test(t.Context(), c, testConfig)
	assertCode(t, err, "invalid_ai_endpoint")
	c.lookup = func(context.Context, string, string) ([]netip.Addr, error) { return nil, errors.New("private") }
	_, err = Test(t.Context(), c, testConfig)
	assertCode(t, err, "ai_unavailable")
}

type pipeListener struct {
	conn  net.Conn
	taken bool
}

func (p *pipeListener) Accept() (net.Conn, error) {
	if p.taken {
		return nil, net.ErrClosed
	}
	p.taken = true
	return p.conn, nil
}
func (p *pipeListener) Addr() net.Addr { return p.conn.LocalAddr() }
func (p *pipeListener) Close() error   { return nil }

// 用进程内 TLS 服务替代实际模型，无需打开端口。DNS 筛选、证书校验、消息解析均照常执行。
func fixture(t *testing.T, handler http.HandlerFunc) *client {
	t.Helper()
	local, remote := net.Pipe()
	server := &httptest.Server{Listener: &pipeListener{conn: remote}, Config: &http.Server{Handler: handler}}
	server.StartTLS()
	t.Cleanup(func() { local.Close(); remote.Close(); server.Close() })
	c := New().(*client)
	c.roots = x509.NewCertPool()
	c.roots.AddCert(server.Certificate())
	var count atomic.Int32
	c.lookup = func(_ context.Context, network, host string) ([]netip.Addr, error) {
		if network != "ip" || host != "example.com" {
			t.Errorf("错误的 DNS 请求 %s %s", network, host)
		}
		if count.Add(1) > 1 {
			t.Error("不得重新解析或重试")
		}
		return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
	}
	c.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != "1.1.1.1:443" {
			t.Errorf("未锁定经过校验的地址 %s", address)
		}
		return local, nil
	}
	return c
}

const jsonAnswer = `{"choices":[{"message":{"content":"OK"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":1}}`

func TestProbe(t *testing.T) {
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Method != "POST" || r.TLS.ServerName != "example.com" || r.Header.Get("Authorization") != "Bearer "+testConfig.APIKey {
			t.Error("请求地址、TLS 域名或鉴权未按配置生效")
		}
		var body completionRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Stream || body.Model != testConfig.Model || len(body.Messages) != 2 || body.Messages[0] != (message{"system", "你正在进行连接测试。"}) || body.Messages[1] != (message{"user", "请只回复 OK。"}) {
			t.Error("测试请求必须使用固定指令")
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		io.WriteString(w, jsonAnswer)
	})
	got, err := Test(t.Context(), c, testConfig)
	if err != nil || got != (Usage{3, 1, true}) {
		t.Fatalf("连接测试异常 %v %v", got, err)
	}
}

func TestUntrustedCertificate(t *testing.T) {
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) { t.Error("证书无效时不得发送请求") })
	c.roots = x509.NewCertPool()
	_, err := Test(t.Context(), c, testConfig)
	assertCode(t, err, "ai_unavailable")
}

func TestStream(t *testing.T) {
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		var body completionRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || !body.Stream || !body.StreamOptions["include_usage"] || len(body.Messages) != 2 || body.Messages[1].Content != "排版" {
			t.Error("流式请求字段错误")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "\ufeff: ping\r\rdata: {\"choices\":[\r\ndata: {\"index\":0,\"delta\":{\"content\":\"# 标题\"}}]}\r\n\r\n")
		w.(http.Flusher).Flush()
		io.WriteString(w, `data: {"choices":[{"delta":{"content":"\n\n正文"},"finish_reason":null}]}

data: {"choices":[{"delta":{},"finish_reason":"stop"}]}

data: {"choices":[],"usage":{"prompt_tokens":12,"completion_tokens":9}}

data: [DONE]

`)
	})
	var chunks []string
	got, err := c.Complete(t.Context(), testConfig, Request{Prompt: "排版"}, func(s string) error { chunks = append(chunks, s); return nil })
	if err != nil || got.Text != "# 标题\n\n正文" || len(chunks) != 2 || strings.Join(chunks, "") != got.Text || got.Usage != (Usage{12, 9, true}) {
		t.Fatalf("SSE 结果错误 %v %v %v", got, chunks, err)
	}
}

func TestErrorsAndRedirect(t *testing.T) {
	for status, code := range map[int]string{401: "ai_auth_failed", 429: "ai_rate_limited", 504: "ai_timeout", 307: "ai_service_error", 500: "ai_service_error"} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Location", "https://example.com/private")
				w.WriteHeader(status)
				io.WriteString(w, "private "+testConfig.APIKey)
			})
			_, err := Test(t.Context(), c, testConfig)
			assertCode(t, err, code)
		})
	}
}

func TestInterrupted(t *testing.T) {
	for _, reason := range []string{"cancel", "callback"} {
		t.Run(reason, func(t *testing.T) {
			c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				io.Copy(io.Discard, r.Body)
				w.Header().Set("Content-Type", "text/event-stream")
				io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"第一段\"}}]}\n\n")
				w.(http.Flusher).Flush()
				select {
				case <-r.Context().Done():
				case <-time.After(3 * time.Second):
					t.Error("停止后应立即关闭上游连接")
				}
			})
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			got, err := c.Complete(ctx, testConfig, Request{}, func(string) error {
				if reason == "cancel" {
					cancel()
					return nil
				}
				return core.Error(403, "revoked", "已失去权限")
			})
			if got.Text != "" {
				t.Error("中断时不应返回候选")
			}
			if reason == "cancel" {
				assertCode(t, err, "ai_cancelled")
			} else {
				assertCode(t, err, "revoked")
			}
		})
	}
	ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	_, err := Test(ctx, New(), testConfig)
	assertCode(t, err, "ai_timeout")
}
