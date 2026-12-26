package aiprovider

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"yechuan/internal/core"
)

const maxResponseBytes = 4 << 20

type client struct {
	lookup func(context.Context, string, string) ([]netip.Addr, error)
	dial   func(context.Context, string, string) (net.Conn, error)
	roots  *x509.CertPool
}

func New() Client {
	d := &net.Dialer{Timeout: 10 * time.Second}
	return &client{lookup: net.DefaultResolver.LookupNetIP, dial: d.DialContext}
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type completionRequest struct {
	Model         string          `json:"model"`
	Messages      []message       `json:"messages"`
	Stream        bool            `json:"stream"`
	StreamOptions map[string]bool `json:"stream_options,omitempty"`
}

func (c *client) Complete(ctx context.Context, cfg Config, input Request, emit func(string) error) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	u, err := validatedConfig(cfg)
	if err != nil {
		return Result{}, err
	}
	if ctx.Err() != nil {
		return Result{}, transportError(ctx, ctx.Err())
	}
	body := completionRequest{
		Model:    cfg.Model,
		Messages: []message{{"system", input.System}, {"user", input.Prompt}},
		Stream:   emit != nil,
	}
	if body.Stream {
		body.StreamOptions = map[string]bool{"include_usage": true}
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return Result{}, core.Error(400, "invalid_ai_request", "模型请求内容无效")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(payload))
	if err != nil {
		return Result{}, invalidEndpoint()
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)

	// 禁止代理、跨请求复用连接和自动重定向。仅在拨号时使用已校验的 IP，证书按原域名校验。
	ips, err := c.lookup(ctx, "ip", u.Hostname())
	if err != nil || len(ips) == 0 {
		return Result{}, transportError(ctx, err)
	}
	for _, ip := range ips {
		if !publicAddress(ip) {
			return Result{}, invalidEndpoint()
		}
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	tr := &http.Transport{
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12, ServerName: u.Hostname(), RootCAs: c.roots},
		TLSHandshakeTimeout:    10 * time.Second,
		MaxResponseHeaderBytes: 64 << 10,
		DisableKeepAlives:      true,
		DisableCompression:     true,
		DialContext: func(_ context.Context, network, _ string) (net.Conn, error) {
			// Transport 可能为复用连接而剥离父上下文，主动绑定本次生成的取消与时限。
			var last error
			for _, ip := range ips {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				conn, err := c.dial(ctx, network, net.JoinHostPort(ip.String(), port))
				if err == nil {
					return conn, nil
				}
				last = err
			}
			return nil, last
		},
	}
	resp, err := tr.RoundTrip(req)
	if err != nil {
		return Result{}, transportError(ctx, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Result{}, statusError(resp.StatusCode)
	}
	if resp.ContentLength > maxResponseBytes {
		return Result{}, tooLarge()
	}
	kind, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil {
		return Result{}, invalidResponse()
	}
	reader := &io.LimitedReader{R: resp.Body, N: maxResponseBytes + 1}
	out := completion{ctx: ctx, emit: emit, secret: cfg.APIKey}
	switch kind {
	case "application/json":
		data, readErr := io.ReadAll(reader)
		if readErr != nil {
			err = transportError(ctx, readErr)
		} else if reader.N > 0 {
			err = out.accept(data, false)
		}
	case "text/event-stream":
		err = out.readStream(reader)
	default:
		err = invalidResponse()
	}
	result := Result{Usage: out.usage}
	switch {
	case ctx.Err() != nil:
		return result, transportError(ctx, ctx.Err())
	case reader.N <= 0:
		return result, tooLarge()
	case err != nil:
		return result, err
	case !out.stopped || strings.TrimSpace(out.text.String()) == "":
		return result, invalidResponse()
	}
	if err := out.preview(true); err != nil {
		return result, err
	}
	if ctx.Err() != nil {
		return result, transportError(ctx, ctx.Err())
	}
	result.Text = out.text.String()
	return result, nil
}

func transportError(ctx context.Context, err error) error {
	var timeout net.Error
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return core.Error(499, "ai_cancelled", "已停止生成")
	case errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.As(err, &timeout) && timeout.Timeout():
		return core.Error(504, "ai_timeout", "模型服务调用超时，请稍后重试")
	default:
		return core.Error(502, "ai_unavailable", "无法连接模型服务，请检查服务地址或稍后重试")
	}
}

func statusError(status int) error {
	switch status {
	case 401, 403:
		return core.Error(502, "ai_auth_failed", "模型服务鉴权失败，请检查密钥和模型权限")
	case 429:
		return core.Error(429, "ai_rate_limited", "模型服务请求受限，请稍后重试或检查服务额度")
	case 408, 504:
		return core.Error(504, "ai_timeout", "模型服务调用超时，请稍后重试")
	default:
		return core.Error(502, "ai_service_error", "模型服务请求失败，请检查服务地址和模型配置")
	}
}
