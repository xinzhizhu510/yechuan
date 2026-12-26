package aiadmin

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"

	"yechuan/internal/aiprovider"
	"yechuan/internal/core"
)

func keyError() error {
	return core.Error(503, "ai_key_unavailable", "模型服务密钥不可用，请检查主密钥或重新配置")
}

func keyCipher() (cipher.AEAD, error) {
	raw, err := hex.DecodeString(os.Getenv("YECHUAN_STORAGE_KEY"))
	if err != nil || len(raw) != 32 {
		return nil, keyError()
	}
	defer clear(raw)
	// 共用部署主密钥，按用途派生子密钥，不能把存储凭据当作模型凭据打开。
	mac := hmac.New(sha256.New, raw)
	mac.Write([]byte("yechuan/ai/api-key/v1"))
	block, err := aes.NewCipher(mac.Sum(nil))
	if err != nil {
		return nil, keyError()
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func (s settings) associatedData() []byte {
	return fmt.Appendf(nil, "%s\x00%d\x00%s\x00%s", s.SpaceID, s.Version, s.Endpoint, s.Model)
}

func (s settings) config() (aiprovider.Config, error) {
	if len(s.SealedKey) == 0 {
		return aiprovider.Config{}, core.Error(400, "ai_key_required", "请填写模型服务密钥")
	}
	aead, err := keyCipher()
	if err != nil {
		return aiprovider.Config{}, err
	}
	plain, err := aead.Open(nil, nil, s.SealedKey, s.associatedData())
	if err != nil {
		return aiprovider.Config{}, keyError()
	}
	defer clear(plain)
	cfg := aiprovider.Config{Endpoint: s.Endpoint, Model: s.Model, APIKey: string(plain)}
	return cfg, aiprovider.Validate(cfg)
}

func (s settings) changed(in settingsInput) (settings, error) {
	if err := validateEdit(in.Version, in.Enabled, s.Version); err != nil {
		return s, err
	}
	if err := validateLimits(in.DailyLimit, in.MonthlyLimit); err != nil {
		return s, err
	}
	next := s
	next.Version++
	next.Enabled = *in.Enabled
	if in.DailyLimit != nil {
		next.DailyLimit = *in.DailyLimit
	}
	if in.MonthlyLimit != nil {
		next.MonthlyLimit = *in.MonthlyLimit
	}
	if in.ClearKey {
		if next.Enabled || in.APIKey != "" || in.Endpoint != nil || in.Model != nil {
			return s, core.Error(400, "invalid_ai_settings", "清除配置时请关闭服务并省略地址、模型和密钥")
		}
		next.Endpoint, next.Model, next.SealedKey = "", "", nil
		return next, nil
	}
	if in.Endpoint != nil {
		next.Endpoint = strings.TrimSpace(*in.Endpoint)
	}
	if in.Model != nil {
		next.Model = strings.TrimSpace(*in.Model)
	}
	// 不能凭修改 URL 把未曾见过的已存密钥转发给另一个服务，包括只改路径的情况。
	if in.APIKey == "" {
		if s.Endpoint != next.Endpoint {
			return s, core.Error(400, "ai_key_required", "首次配置或修改服务地址时必须重新填写密钥")
		}
		old, err := s.config()
		if err != nil {
			return s, err
		}
		in.APIKey = old.APIKey
	}
	cfg := aiprovider.Config{Endpoint: next.Endpoint, Model: next.Model, APIKey: in.APIKey}
	if err := aiprovider.Validate(cfg); err != nil {
		return s, err
	}
	aead, err := keyCipher()
	if err != nil {
		return s, err
	}
	next.SealedKey = aead.Seal(nil, nil, []byte(in.APIKey), next.associatedData())
	return next, nil
}
