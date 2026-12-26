package aiadmin

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"yechuan/internal/core"
)

func ptr[T any](x T) *T { return &x }

func wantCode(t *testing.T, err error, want string) {
	t.Helper()
	if code, _ := core.PublicProblem(err); err == nil || code != want {
		t.Fatalf("期望 %s，实际错误 %v", want, err)
	}
}

const testKey = "sk-public-unit-test-placeholder"

func configured(t *testing.T) settings {
	t.Helper()
	t.Setenv("YECHUAN_STORAGE_KEY", strings.Repeat("ab", 32))
	zero := settings{SpaceID: core.ID()}
	s, err := zero.changed(settingsInput{Version: &zero.Version, Enabled: ptr(true), Endpoint: ptr("https://api.example.com/v1"), Model: ptr("test"), APIKey: testKey, DailyLimit: ptr(2), MonthlyLimit: ptr(10)})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestStoredKeyIsolation(t *testing.T) {
	s := configured(t)
	cfg, err := s.config()
	if err != nil || cfg.APIKey != testKey || bytes.Contains(s.SealedKey, []byte(testKey)) {
		t.Fatal("密钥未按预期加解密")
	}
	data, err := json.Marshal([]any{s, Lease{ID: core.ID(), Config: cfg}, cfg})
	if err != nil || bytes.Contains(data, []byte(testKey)) {
		t.Fatal("密钥出现在响应中")
	}
	for _, tamper := range []func(*settings){
		func(s *settings) { s.SpaceID = core.ID() },
		func(s *settings) { s.Version++ },
		func(s *settings) { s.Endpoint = "https://other.example.com/v1" },
		func(s *settings) { s.Model = "other" },
		func(s *settings) { s.SealedKey = bytes.Clone(s.SealedKey); s.SealedKey[0] ^= 1 },
		func(s *settings) { s.SealedKey = s.SealedKey[:4] },
	} {
		other := s
		tamper(&other)
		_, err := other.config()
		wantCode(t, err, "ai_key_unavailable")
	}
	for _, key := range []string{"", "bad", strings.Repeat("bc", 32)} {
		t.Setenv("YECHUAN_STORAGE_KEY", key)
		_, err := s.config()
		wantCode(t, err, "ai_key_unavailable")
	}
}

func TestUpdateSettings(t *testing.T) {
	s := configured(t)
	change := settingsInput{Enabled: ptr(false), Version: &s.Version, DailyLimit: ptr(0), Model: ptr("other")}
	next, err := s.changed(change)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := next.config()
	if err != nil || next.Enabled || next.Version != 2 || next.DailyLimit != 0 || next.MonthlyLimit != 10 || cfg.Model != "other" || cfg.APIKey != testKey || bytes.Equal(s.SealedKey, next.SealedKey) {
		t.Fatal("修改开关和限额时应保留原密钥、更新版本并重新加密")
	}
	_, err = next.changed(change)
	wantCode(t, err, "ai_policy_changed")
	for _, url := range []string{"https://other.example.com/v1", "https://api.example.com/other/v1", "https://api.example.com:8080/v1"} {
		change.Endpoint = ptr(url)
		_, err = s.changed(change)
		wantCode(t, err, "ai_key_required")
	}
	change.APIKey = "sk-new-test-key"
	updated, err := s.changed(change)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err = updated.config()
	if err != nil || cfg.APIKey != change.APIKey || cfg.Endpoint != *change.Endpoint {
		t.Fatal("指定新密钥时应允许更换地址")
	}
	change.Endpoint = ptr("http://localhost/v1")
	_, err = s.changed(change)
	wantCode(t, err, "invalid_ai_endpoint")
}

func TestClearSettings(t *testing.T) {
	s := configured(t)
	t.Setenv("YECHUAN_STORAGE_KEY", "")
	clear := settingsInput{Enabled: ptr(true), Version: &s.Version, ClearKey: true}
	_, err := s.changed(clear)
	wantCode(t, err, "invalid_ai_settings")
	clear.Enabled = ptr(false)
	next, err := s.changed(clear)
	if err != nil || next.Enabled || len(next.SealedKey) > 0 || next.Endpoint != "" || next.Model != "" {
		t.Fatal("无法解密旧密钥时也应能清除")
	}
	_, err = next.changed(settingsInput{Enabled: ptr(true), Version: &next.Version})
	wantCode(t, err, "ai_key_required")
}

func TestSettingsValidation(t *testing.T) {
	for _, in := range []settingsInput{
		{Version: ptr(uint32(0))}, {Enabled: ptr(false)},
		{Version: ptr(uint32(0)), Enabled: ptr(false), ClearKey: true, Model: ptr("test")},
	} {
		_, err := (settings{}).changed(in)
		wantCode(t, err, "invalid_ai_settings")
	}
	wantCode(t, validateLimits(ptr(-1), nil), "invalid_ai_quota")
	wantCode(t, validateLimits(nil, ptr(100_000_001)), "invalid_ai_quota")
	if validateLimits(ptr(0), ptr(100_000_000)) != nil {
		t.Fatal("限额边界应可用")
	}
}
