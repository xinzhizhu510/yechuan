// Package aiprovider 提供无状态的聊天补全调用，配置只取自当前请求所属的空间。
package aiprovider

import (
	"context"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"yechuan/internal/core"
)

type Config struct {
	Endpoint string `json:"endpoint"`
	Model    string `json:"model"`
	APIKey   string `json:"-"`
}

type Request struct {
	System, Prompt string
}

type Usage struct {
	InputTokens  int  `json:"inputTokens"`
	OutputTokens int  `json:"outputTokens"`
	Known        bool `json:"known"`
}

type Result struct {
	Text  string
	Usage Usage
}

// Complete 的回调只提供预览。只有 err 为 nil 时 Result.Text 才可采纳。
type Client interface {
	Complete(context.Context, Config, Request, func(string) error) (Result, error)
}

// 连接测试不接收调用方提供的素材。
func Test(ctx context.Context, c Client, cfg Config) (Usage, error) {
	if err := Validate(cfg); err != nil {
		return Usage{}, err
	}
	res, err := c.Complete(ctx, cfg, Request{System: "你正在进行连接测试。", Prompt: "请只回复 OK。"}, nil)
	return res.Usage, err
}

var (
	visibleASCII = regexp.MustCompile(`^[!-~]+$`)
	label        = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)
	endpointPath = regexp.MustCompile(`^(/[A-Za-z0-9_~.-]+)*/(v1|chat/completions)$`)
)

// Validate 只检查静态配置，真正发起请求时再解析并锁定地址。
func Validate(cfg Config) error {
	_, err := validatedConfig(cfg)
	return err
}

func validatedConfig(cfg Config) (*url.URL, error) {
	if len(cfg.Model) > 128 || !visibleASCII.MatchString(cfg.Model) {
		return nil, core.Error(400, "invalid_ai_model", "请填写 1 至 128 个可见 ASCII 字符的模型标识")
	}
	if len(cfg.APIKey) > 4096 || !visibleASCII.MatchString(cfg.APIKey) {
		return nil, core.Error(400, "invalid_ai_key", "请填写有效的模型服务密钥")
	}
	return completionURL(cfg.Endpoint)
}

func invalidEndpoint() error {
	return core.Error(400, "invalid_ai_endpoint", "请使用公网 HTTPS 模型服务地址，路径可为 /v1 或 /chat/completions")
}

func completionURL(endpoint string) (*url.URL, error) {
	if len(endpoint) > 1024 || strings.ContainsAny(endpoint, "?#%") || !visibleASCII.MatchString(endpoint) {
		return nil, invalidEndpoint()
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || strings.HasSuffix(u.Host, ":") || !validHost(u.Hostname()) {
		return nil, invalidEndpoint()
	}
	if p := u.Port(); p != "" {
		if port, err := strconv.ParseUint(p, 10, 16); err != nil || port == 0 {
			return nil, invalidEndpoint()
		}
	}
	u.Path = strings.TrimSuffix(u.Path, "/")
	if u.Path == "" {
		u.Path = "/v1"
	}
	if !endpointPath.MatchString(u.Path) || strings.Contains(u.Path, "/../") || strings.Contains(u.Path, "/./") {
		return nil, invalidEndpoint()
	}
	if strings.HasSuffix(u.Path, "/v1") {
		u.Path += "/chat/completions"
	}
	return u, nil
}

func validHost(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		return publicAddress(ip)
	}
	host = strings.ToLower(host)
	if len(host) > 253 || !strings.Contains(host, ".") || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return false
	}
	for _, part := range strings.Split(host, ".") {
		if !label.MatchString(part) {
			return false
		}
	}
	// 禁止把有歧义的数字地址交给系统解析器。
	last := host[strings.LastIndexByte(host, '.')+1:]
	return last[0] >= 'a' && last[0] <= 'z'
}

// IsGlobalUnicast 仍可能包含共享、保留、文档示例及协议转换地址。
var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}
var globalV6 = netip.MustParsePrefix("2000::/3")

func publicAddress(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" || (ip.Is6() && !globalV6.Contains(ip)) {
		return false
	}
	for _, p := range reserved {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}
