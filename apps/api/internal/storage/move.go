package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"gorm.io/gorm"
)

var ErrSourceChanged = errors.New("源文件位置或大小已变化，请重新核对迁移范围")

// Move 由后台任务在单文件事务内调用。目标独立于新文件的写入策略。
// 调用方须在同一事务中记录成功进度。仅在确认回滚且尚未重新领取该项时执行 cleanup。
func (s Store) Move(ctx context.Context, tx *gorm.DB, target, kind, id string, expectedSize int64, nonce, expectedKey string) (cleanup func(), err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if target != "mysql" && target != "cos" || !safeID.MatchString(id) || !safeID.MatchString(nonce) || !validSize(kind, expectedSize) {
		return nil, ErrIntegrity
	}
	if s.client == nil || tx == nil || tx.Statement == nil {
		return nil, ErrUnavailable
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return nil, ErrUnavailable
	}

	r := moveRepository{tx: tx, kind: kind, id: id, size: expectedSize}
	src, err := r.lockSource(ctx)
	if err != nil {
		return nil, err
	}
	if err := src.check(target, expectedSize, expectedKey); err != nil {
		return nil, err
	}
	if target == "mysql" {
		data, err := s.read(ctx, *src.remote)
		if err != nil {
			return nil, err
		}
		return nil, r.restore(ctx, *src.remote, data)
	}
	digest := sha256.Sum256(src.local)
	obj := object{Kind: kind, ID: id, Bucket: s.bucket, Region: s.region, Key: s.prefix + "/" + kind + "/" + id + "/" + nonce, Size: expectedSize, Digest: digest[:]}
	cleanup, err = s.uploadAndVerify(ctx, obj, src.local)
	if err != nil {
		return cleanup, err
	}
	return cleanup, r.register(ctx, obj)
}

type moveSource struct {
	local        []byte
	remote       *object
	originalHash []byte
}

// 附件和原件均不允许空文件。遇到两处都有内容或两处均缺失时不猜测哪份有效。
func (src moveSource) check(target string, size int64, key string) error {
	if (src.remote != nil) == (len(src.local) > 0) {
		return ErrIntegrity
	}
	if (target == "mysql") != (src.remote != nil) {
		return ErrSourceChanged
	}
	var digest []byte
	if src.remote != nil {
		if src.remote.Size != size || src.remote.Key != key {
			return ErrSourceChanged
		}
		digest = src.remote.Digest
		if len(digest) != sha256.Size {
			return ErrIntegrity
		}
	} else {
		if int64(len(src.local)) != size || key != "" {
			return ErrSourceChanged
		}
		if src.originalHash != nil {
			sum := sha256.Sum256(src.local)
			digest = sum[:]
		}
	}
	if src.originalHash != nil && !bytes.Equal(src.originalHash, digest) {
		return ErrIntegrity
	}
	return nil
}

// 与原件下载接口相同，报告中的摘要是导入时的独立校验依据。
func originalDigest(report []byte, id string) ([]byte, error) {
	var summary struct {
		BookID string `json:"bookId"`
		Digest string `json:"sha256"`
	}
	if json.Unmarshal(report, &summary) != nil || summary.BookID != id || len(summary.Digest) != sha256.Size*2 {
		return nil, ErrIntegrity
	}
	digest, err := hex.DecodeString(summary.Digest)
	if err != nil || hex.EncodeToString(digest) != summary.Digest {
		return nil, ErrIntegrity
	}
	return digest, nil
}

func (s Store) uploadAndVerify(ctx context.Context, obj object, data []byte) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// 上传响应丢失时云端也可能已有文件。仅允许清理本次任务写入的键。
	cleanup := sync.OnceFunc(func() {
		bounded, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := s.client.Remove(bounded, obj.Key); err != nil {
			slog.Warn("迁移回滚未能清理新对象，请核对对象清单")
		}
	})
	if err := s.client.Put(ctx, obj.Key, data); err != nil {
		return cleanup, ErrUnavailable
	}
	_, err := s.read(ctx, obj)
	return cleanup, err
}
