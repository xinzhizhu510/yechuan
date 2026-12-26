package share

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"strings"
)

// 沿用团队账号的 PBKDF2 参数。固定长度字段前 16 字节为每条链接独立生成的盐。
const passwordRounds = 600000

func validSharePassword(password string) bool {
	return len(password) >= 6 && len(password) <= 72 && strings.TrimSpace(password) != ""
}

func hashPassword(password string) ([]byte, error) {
	var salt [16]byte
	rand.Read(salt[:])
	hash, err := pbkdf2.Key(sha256.New, password, salt[:], passwordRounds, 32)
	if err != nil {
		return nil, err
	}
	return append(salt[:], hash...), nil
}

func verifyPassword(hash []byte, password string) bool {
	if len(hash) != 48 || !validSharePassword(password) {
		return false
	}
	key, err := pbkdf2.Key(sha256.New, password, hash[:16], passwordRounds, 32)
	return err == nil && subtle.ConstantTimeCompare(key, hash[16:]) == 1
}
