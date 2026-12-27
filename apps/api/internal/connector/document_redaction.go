package connector

import (
	"encoding/base64"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"yechuan/internal/airedact"
	"yechuan/internal/core"
	"yechuan/internal/library"
)

var (
	connectorSecret = regexp.MustCompile(`(?i)yc_mcp_[0-9a-f]{64}`)
	blockedDocument = regexp.MustCompile(`(?im)---+\s*(?:BEGIN|END) [^\n]*PRIVATE KEY|^-- (?:MySQL|PostgreSQL database|MariaDB) dump\b`)
)

func contentBlocked() error {
	return core.Error(422, "sensitive_content", "存在高风险内容或无法可靠脱敏的凭据，请移除后再试")
}

// 先对整份原文脱敏，再截取搜索片段，避免局部截取后丢失密钥字段名。
func sanitizeText(source string) (string, int, error) {
	if blockedDocument.MatchString(source) || !utf8.ValidString(source) {
		return "", 0, contentBlocked()
	}
	out, count, ok := airedact.MaskRange(source, 0, len(source))
	if !ok {
		return "", 0, contentBlocked()
	}
	out = connectorSecret.ReplaceAllStringFunc(out, func(string) string { count++; return "*****" })
	return out, count, nil
}

func safeLabel(s string) string {
	text, _, err := sanitizeText(s)
	if err != nil {
		return "已隐藏"
	}
	return text
}

func checkedFile(a Asset) (core.File, int, error) {
	if len(a.Data) > base64.StdEncoding.EncodedLen(5<<20) {
		return core.File{}, 0, core.Error(413, "asset_size", "单个文件不能超过 5 MiB")
	}
	data, err := base64.StdEncoding.Strict().DecodeString(a.Data)
	if err != nil {
		return core.File{}, 0, core.Error(400, "asset_content", "附件内容格式错误")
	}
	name, n, err := sanitizeText(a.Name)
	if err != nil {
		return core.File{}, 0, err
	}
	file, err := library.ValidateFile(name, data)
	if err != nil {
		return core.File{}, 0, err
	}
	base := strings.ToLower(file.Name)
	switch filepath.Ext(base) {
	case ".key", ".p12", ".pfx", ".pem", ".sql", ".dump", ".env", ".ppk":
		return core.File{}, 0, contentBlocked()
	}
	if strings.HasPrefix(base, ".env.") || base == "id_rsa" || base == "id_ed25519" || blockedDocument.Match(data) {
		return core.File{}, 0, contentBlocked()
	}
	if !strings.HasPrefix(file.MediaType, "image/") && utf8.Valid(data) {
		body, m, err := sanitizeText(string(data))
		if err != nil {
			return core.File{}, 0, err
		}
		n += m
		if m > 0 {
			file, err = library.ValidateFile(name, []byte(body))
			if err != nil {
				return core.File{}, 0, err
			}
		}
	}
	return file, n, nil
}

// SanitizeAsset 在进入临时区前执行，写入文档时仍需检查对应授权以及实际引用。
func SanitizeAsset(a Asset) (Asset, int, error) {
	f, n, err := checkedFile(a)
	if err != nil {
		return Asset{}, 0, err
	}
	return Asset{Name: f.Name, Data: base64.StdEncoding.EncodeToString(f.Data)}, n, nil
}
