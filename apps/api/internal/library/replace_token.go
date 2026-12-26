package library

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// 凭据仅证明当前账号已取得该文档、该版本、该组参数的完整差异，不替代写入时的授权。
type previewKey [32]byte

func (key previewKey) issue(uid string, in applyRequest, now time.Time) string {
	stamp := strconv.FormatInt(now.Unix(), 10)
	mac := hmac.New(sha256.New, key[:])
	// 参数已经校验，所有字段均不允许 NUL。
	fmt.Fprintf(mac, "%s\x00%s\x00%s\x00%s\x00%d\x00%s\x00%s\x00%s", stamp, uid, in.BookID, in.NodeID, in.Version, in.Scope, in.Find, *in.Replace)
	return stamp + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (key previewKey) valid(uid string, in applyRequest, now time.Time) bool {
	stamp, _, ok := strings.Cut(in.Token, ".")
	unix, err := strconv.ParseInt(stamp, 10, 64)
	if !ok || err != nil || unix > now.Unix() || unix <= now.Add(-15*time.Minute).Unix() {
		return false
	}
	return hmac.Equal([]byte(in.Token), []byte(key.issue(uid, in, time.Unix(unix, 0))))
}
