// Package storage 为附件和迁移原件提供可切换的存储，读取总是依据持久化的位置。
package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"regexp"
	"strings"
)

const (
	Asset       = "assets"
	Import      = "imports"
	parallelism = 4
)

var (
	ErrUnavailable = errors.New("文件存储暂时不可用，请联系管理员检查存储配置")
	ErrIntegrity   = errors.New("文件完整性校验失败，请联系管理员核对备份")
	safePrefix     = regexp.MustCompile(`^[A-Za-z0-9_-]+(/[A-Za-z0-9_-]+)*$`)
	safeID         = regexp.MustCompile(`^[a-f0-9]{32}$`)
)

type Client interface {
	Put(context.Context, string, []byte) error
	Get(context.Context, string, int64) ([]byte, error)
	Remove(context.Context, string) error
}

// Store 的零值只使用 MySQL。切回 MySQL 后可保留客户端以读取既有的 COS 对象。
type Store struct {
	client                 Client
	bucket, region, prefix string
	writeCOS               bool
}

func New(driver, bucket, region, prefix string, client Client) (Store, error) {
	if driver != "mysql" && driver != "cos" {
		return Store{}, errors.New("YECHUAN_STORAGE_DRIVER 仅支持 mysql 或 cos")
	}
	if client == nil {
		if driver == "cos" || bucket != "" || region != "" {
			return Store{}, errors.New("请完整设置腾讯云 COS 存储桶、地域和访问凭据")
		}
		return Store{}, nil
	}
	if bucket == "" || region == "" || len(bucket) > 128 || len(region) > 64 {
		return Store{}, errors.New("腾讯云 COS 存储桶或地域配置无效")
	}
	prefix = strings.TrimSuffix(prefix, "/")
	if prefix == "" || len(prefix) > 384 || !safePrefix.MatchString(prefix) {
		return Store{}, errors.New("YECHUAN_COS_PREFIX 需为不超过 384 字节的相对路径，仅允许英文字母、数字、下划线、连字符及目录分隔符")
	}
	return Store{client: client, bucket: bucket, region: region, prefix: prefix, writeCOS: driver == "cos"}, nil
}

func validSize(kind string, size int64) bool {
	return size > 0 && (kind == Asset && size <= 5<<20 || kind == Import && size <= 32<<20)
}

// 桶和地域必须和登记信息吻合。前缀允许调整，旧对象仍按原键访问。
func (s Store) read(ctx context.Context, obj object) ([]byte, error) {
	if s.client == nil || s.bucket != obj.Bucket || s.region != obj.Region {
		return nil, ErrUnavailable
	}
	prefix, nonce, ok := strings.Cut(obj.Key, "/"+obj.Kind+"/"+obj.ID+"/")
	if !ok || !safePrefix.MatchString(prefix) || !safeID.MatchString(nonce) || !validSize(obj.Kind, obj.Size) {
		return nil, ErrIntegrity
	}
	data, err := s.client.Get(ctx, obj.Key, obj.Size)
	if err != nil {
		return nil, ErrUnavailable
	}
	digest := sha256.Sum256(data)
	if int64(len(data)) != obj.Size || !bytes.Equal(digest[:], obj.Digest) {
		return nil, ErrIntegrity
	}
	return data, nil
}
