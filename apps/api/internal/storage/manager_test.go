package storage

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

func TestSettingsEncryptionAndVersion(t *testing.T) {
	initial := Config{Driver: "mysql", Prefix: "yechuan"}
	cfg := Config{Driver: "cos", Bucket: "test-1250000000", Region: "ap-guangzhou", Prefix: "yechuan", SecretID: "mock-secret-id", SecretKey: "mock-secret-key", SessionToken: "mock-token"}
	for _, invalid := range []string{"00", strings.Repeat("x", 64), strings.Repeat("a", 66)} {
		if _, err := NewManager(initial, invalid); !errors.Is(err, ErrSettingsKey) {
			t.Fatal("无效主密钥未被拒绝")
		}
	}
	m, err := NewManager(initial, strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := m.decode(settingsRecord{}); err != nil || got != initial {
		t.Fatal("首次保存前应使用环境配置")
	}
	sealed, err := m.encode(cfg, 3)
	if err != nil || bytes.Contains(sealed, []byte("mock-")) {
		t.Fatal("凭据未加密")
	}
	second, err := m.encode(cfg, 3)
	if err != nil || bytes.Equal(sealed, second) {
		t.Fatal("相同输入未使用独立随机值")
	}
	row := settingsRecord{Singleton: 1, Version: 3, Sealed: sealed}
	if got, err := m.decode(row); err != nil || got != cfg {
		t.Fatal("无法读取已保存配置")
	}
	for _, key := range []string{"", strings.Repeat("01", 32)} {
		other, err := NewManager(initial, key)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := other.decode(row); !errors.Is(err, ErrSettingsKey) {
			t.Fatal("错误或缺失的主密钥不应回退到环境配置")
		}
		if key == "" {
			if _, err := other.encode(cfg, 1); !errors.Is(err, ErrSettingsKey) {
				t.Fatal("无主密钥时禁止保存")
			}
		}
	}
	for _, bad := range []settingsRecord{{Version: 4, Sealed: sealed}, {Version: 3, Sealed: sealed[:3]}, {Version: 0, Sealed: sealed}, {Version: 1}} {
		if _, err := m.decode(bad); !errors.Is(err, ErrSettingsKey) {
			t.Fatal("未拒绝损坏或版本不匹配的配置")
		}
	}
}

type probeClient struct {
	failure string
	key     string
	payload []byte
	removed bool
	cancel  context.CancelFunc
}

func (p *probeClient) Put(ctx context.Context, key string, data []byte) error {
	p.key = key
	p.payload = bytes.Clone(data)
	if p.failure == "put" {
		return errors.New("private-credentials")
	}
	if p.failure == "cancel" {
		p.cancel()
		return ctx.Err()
	}
	return nil
}

func (p *probeClient) Get(_ context.Context, key string, size int64) ([]byte, error) {
	if key != p.key || int64(len(p.payload)) != size || p.failure == "read" {
		return nil, errors.New("private-credentials")
	}
	if p.failure == "verify" {
		p.payload[0] ^= 1
	}
	return p.payload, nil
}

func (p *probeClient) Remove(ctx context.Context, key string) error {
	p.removed = ctx.Err() == nil && key == p.key
	if p.failure == "cleanup" {
		return errors.New("private-credentials")
	}
	return nil
}

func TestProbeAlwaysCleansUp(t *testing.T) {
	for op, want := range map[string]error{"": nil, "cancel": ErrProbeWrite, "put": ErrProbeWrite, "read": ErrProbeRead, "verify": ErrProbeRead, "cleanup": ErrProbeCleanup} {
		ctx, cancel := context.WithCancel(t.Context())
		p := &probeClient{failure: op, cancel: cancel}
		s, err := New("cos", "bucket", "region", "private/team", p)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		err = s.Probe(ctx)
		cancel()
		if !errors.Is(err, want) || !p.removed || len(p.payload) != 32 || !strings.HasPrefix(p.key, "private/team/.yechuan-check/") {
			t.Fatalf("探测异常或错误未脱敏，阶段 %q", op)
		}
	}
}
