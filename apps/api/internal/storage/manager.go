package storage

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"yechuan/internal/platform/cosstore"
)

var (
	ErrSettingsKey      = errors.New("文件存储配置无法加解密，请检查 YECHUAN_STORAGE_KEY")
	ErrSettingsConflict = errors.New("存储设置已变更，请重新加载后确认")
	ErrLocationLocked   = errors.New("已有云端文件，不能更换存储桶或地域")
)

// Config 只在服务端创建客户端和加密持久化时使用。接口以独立的响应类型返回非敏感字段。
type Config struct {
	Driver, Bucket, Region, Prefix    string
	SecretID, SecretKey, SessionToken string
}

func (c Config) CredentialsSet() bool { return c.SecretID != "" && c.SecretKey != "" }

func (c Config) Open() (Store, error) {
	var client Client
	if c.Bucket != "" || c.Region != "" || c.SecretID != "" || c.SecretKey != "" || c.SessionToken != "" {
		if len(c.SecretID) > 256 || len(c.SecretKey) > 256 || len(c.SessionToken) > 8192 {
			return Store{}, errors.New("COS 凭据长度超过限制")
		}
		sdk, err := cosstore.New(c.Bucket, c.Region, c.SecretID, c.SecretKey, c.SessionToken)
		if err != nil {
			return Store{}, err
		}
		client = sdk
	}
	return New(c.Driver, c.Bucket, c.Region, c.Prefix, client)
}

type Manager struct {
	defaults Config
	cipher   cipher.AEAD
}

// 旧环境仍可读取环境配置。管理员首次持久化前必须提供独立的 32 字节主密钥。
func NewManager(defaults Config, key string) (*Manager, error) {
	if _, err := defaults.Open(); err != nil {
		return nil, err
	}
	m := &Manager{defaults: defaults}
	if key == "" {
		return m, nil
	}
	raw, err := hex.DecodeString(key)
	if err != nil || len(raw) != 32 {
		return nil, ErrSettingsKey
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, ErrSettingsKey
	}
	m.cipher, err = cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, ErrSettingsKey
	}
	return m, nil
}

func settingsAAD(version uint32) []byte {
	return []byte("yechuan/storage/v1/" + strconv.FormatUint(uint64(version), 10))
}

func (m *Manager) encode(c Config, version uint32) ([]byte, error) {
	if m.cipher == nil {
		return nil, ErrSettingsKey
	}
	plain, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	defer clear(plain)
	return m.cipher.Seal(nil, nil, plain, settingsAAD(version)), nil
}

func (m *Manager) decode(row settingsRecord) (Config, error) {
	if row.Version == 0 && len(row.Sealed) == 0 {
		return m.defaults, nil
	}
	if m.cipher == nil || row.Version == 0 {
		return Config{}, ErrSettingsKey
	}
	plain, err := m.cipher.Open(nil, nil, row.Sealed, settingsAAD(row.Version))
	if err != nil {
		return Config{}, ErrSettingsKey
	}
	defer clear(plain)
	var cfg Config
	if json.Unmarshal(plain, &cfg) != nil {
		return Config{}, ErrSettingsKey
	}
	return cfg, nil
}

type Settings struct {
	Config         Config
	Version        uint32
	LocationLocked bool
	bucket, region string
}

func (s Settings) CheckLocation(c Config) error {
	if s.LocationLocked && c.Driver == "cos" && (c.Bucket != s.bucket || c.Region != s.region) {
		return ErrLocationLocked
	}
	return nil
}

// 旧库可能仅剩对象记录，环境文件已无凭据。锁定目标来自对象登记，仍可在后台补录凭据。
func (s Settings) DisplayLocation() (string, string) {
	if s.LocationLocked {
		return s.bucket, s.region
	}
	return s.Config.Bucket, s.Config.Region
}

func (s Settings) CredentialsSet() bool {
	bucket, region := s.DisplayLocation()
	return s.Config.CredentialsSet() && s.Config.Bucket == bucket && s.Config.Region == region
}

func (c Config) Normalized() Config {
	c.Bucket = strings.TrimSpace(c.Bucket)
	c.Region = strings.TrimSpace(c.Region)
	c.Prefix = strings.TrimSpace(c.Prefix)
	if c.Prefix == "" {
		c.Prefix = "yechuan"
	}
	return c
}

type managerKey struct{}

func WithManager(ctx context.Context, m *Manager) context.Context {
	return context.WithValue(ctx, managerKey{}, m)
}
func manager(ctx context.Context) *Manager {
	m, _ := ctx.Value(managerKey{}).(*Manager)
	return m
}
