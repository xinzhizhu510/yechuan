package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
)

func TestMoveRequiresValidInputAndTransaction(t *testing.T) {
	s, err := New("mysql", "bucket", "region", "prefix", &testClient{})
	if err != nil {
		t.Fatal(err)
	}
	id := strings.Repeat("e", 32)
	nonce := strings.Repeat("f", 32)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, tc := range []struct {
		ctx                     context.Context
		target, kind, id, nonce string
		size                    int64
		want                    error
	}{
		{ctx, "cos", Asset, id, nonce, 1, context.Canceled},
		{t.Context(), "cos", Asset, id, nonce, 1, ErrUnavailable},
		{t.Context(), "other", Asset, id, nonce, 1, ErrIntegrity},
		{t.Context(), "cos", "other", id, nonce, 1, ErrIntegrity},
		{t.Context(), "cos", Asset, "../", nonce, 1, ErrIntegrity},
		{t.Context(), "cos", Asset, id, "../", 1, ErrIntegrity},
		{t.Context(), "cos", Asset, id, nonce, 0, ErrIntegrity},
		{t.Context(), "cos", Asset, id, nonce, 5<<20 + 1, ErrIntegrity},
		{t.Context(), "mysql", Import, id, nonce, 32<<20 + 1, ErrIntegrity},
	} {
		cleanup, err := s.Move(tc.ctx, &gorm.DB{Statement: &gorm.Statement{}}, tc.target, tc.kind, tc.id, tc.size, tc.nonce, "")
		if cleanup != nil || !errors.Is(err, tc.want) {
			t.Errorf("%s %s %d 得到 %v，期望 %v", tc.target, tc.kind, tc.size, err, tc.want)
		}
	}
}

func TestMoveOriginalReport(t *testing.T) {
	id := strings.Repeat("a", 32)
	sum := sha256.Sum256([]byte("abc"))
	digest := hex.EncodeToString(sum[:])
	report := `{"bookId":"` + id + `","sha256":"` + digest + `","title":"示例"}`
	actual, err := originalDigest([]byte(report), id)
	if err != nil || !bytes.Equal(actual, sum[:]) {
		t.Fatal("无法读取原件摘要", err)
	}
	for _, bad := range []string{
		"{", "{}", strings.Replace(report, id, "different", 1), strings.Replace(report, digest, digest[1:], 1),
		strings.Replace(report, digest, strings.ToUpper(digest), 1), strings.Replace(report, digest, strings.Repeat("z", 64), 1),
	} {
		if _, err := originalDigest([]byte(bad), id); !errors.Is(err, ErrIntegrity) {
			t.Errorf("损坏报告未被拒绝，得到 %v", err)
		}
	}
}

func TestMoveChecksExclusiveSourceAndSnapshot(t *testing.T) {
	local := []byte("abc")
	sum := sha256.Sum256(local)
	bad := sha256.Sum256([]byte("xyz"))
	remote := &object{Size: 3, Digest: sum[:], Key: "source"}
	for _, tc := range []struct {
		name        string
		source      moveSource
		target, key string
		want        error
	}{
		{"本地附件", moveSource{local: local}, "cos", "", nil},
		{"本地原件", moveSource{local: local, originalHash: sum[:]}, "cos", "", nil},
		{"云端原件", moveSource{remote: remote, originalHash: sum[:]}, "mysql", "source", nil},
		{"无来源", moveSource{}, "cos", "", ErrIntegrity},
		{"双份冲突", moveSource{local: local, remote: remote}, "mysql", "source", ErrIntegrity},
		{"本地来源变更", moveSource{remote: remote}, "cos", "", ErrSourceChanged},
		{"云端来源变更", moveSource{local: local}, "mysql", "source", ErrSourceChanged},
		{"本地大小变化", moveSource{local: local[:2]}, "cos", "", ErrSourceChanged},
		{"云端大小变化", moveSource{remote: &object{Size: 4, Key: "source", Digest: sum[:]}}, "mysql", "source", ErrSourceChanged},
		{"本地来源键异常", moveSource{local: local}, "cos", "source", ErrSourceChanged},
		{"云端来源键变化", moveSource{remote: remote}, "mysql", "old", ErrSourceChanged},
		{"本地原件篡改", moveSource{local: local, originalHash: bad[:]}, "cos", "", ErrIntegrity},
		{"云端映射篡改", moveSource{remote: remote, originalHash: bad[:]}, "mysql", "source", ErrIntegrity},
		{"云端摘要缺失", moveSource{remote: &object{Size: 3, Key: "source"}}, "mysql", "source", ErrIntegrity},
	} {
		if err := tc.source.check(tc.target, 3, tc.key); !errors.Is(err, tc.want) {
			t.Errorf("%s 得到 %v，期望 %v", tc.name, err, tc.want)
		}
	}
}

func TestMovePartOrderAndBoundaries(t *testing.T) {
	part := bytes.Repeat([]byte{7}, movePartSize)
	const size = movePartSize + 1
	data, err := appendPart(nil, 0, part, size)
	if err != nil || !bytes.Equal(data, part) {
		t.Fatal("首段读取失败", err)
	}
	part[0] = 3 // 模拟 MySQL 游标复用底层缓冲区。
	if data[0] != 7 {
		t.Fatal("分段内容被后续读取改写")
	}
	for _, tc := range []struct {
		data   []byte
		number int
		part   []byte
	}{
		{nil, 1, part}, {nil, 0, part[1:]}, {nil, 0, nil},
		{data, 0, part[:1]}, {data, 2, part[:1]}, {data, 1, part[:2]}, {data, 1, nil},
	} {
		if _, err := appendPart(tc.data, tc.number, tc.part, size); !errors.Is(err, ErrIntegrity) {
			t.Errorf("损坏分段 %d 未被拒绝", tc.number)
		}
	}
	data, err = appendPart(data, 1, part[:1], size)
	if err != nil || len(data) != size || data[size-1] != 3 {
		t.Fatal("尾段读取失败", err)
	}
	if _, err := appendPart(data, 2, part[:1], size); !errors.Is(err, ErrIntegrity) {
		t.Fatal("未拒绝尾段后多余的内容")
	}
}

type moveClient struct {
	testClient
	putErr, getErr error
	key            string
	bounded        bool
}

func (c *moveClient) Put(_ context.Context, key string, _ []byte) error { c.key = key; return c.putErr }
func (c *moveClient) Get(ctx context.Context, key string, size int64) ([]byte, error) {
	c.reads++
	if key != c.key || size != 3 {
		return nil, errors.New("回读位置错误")
	}
	return c.data, c.getErr
}
func (c *moveClient) Remove(ctx context.Context, key string) error {
	deadline, ok := ctx.Deadline()
	c.bounded = ok && ctx.Err() == nil && time.Until(deadline) <= 5*time.Second
	return c.testClient.Remove(ctx, key)
}

func TestMoveUploadVerificationAndRollback(t *testing.T) {
	id := strings.Repeat("a", 32)
	data := []byte("abc")
	sum := sha256.Sum256(data)
	obj := object{Kind: Asset, ID: id, Bucket: "bucket", Region: "region", Key: "test/assets/" + id + "/" + strings.Repeat("2", 32), Size: 3, Digest: sum[:]}
	failure := errors.New("模拟云存储故障")
	for _, tc := range []struct {
		name, received       string
		putErr, getErr, want error
		reads                int
	}{
		{"上传异常", "abc", failure, nil, ErrUnavailable, 0},
		{"回读异常", "abc", nil, failure, ErrUnavailable, 1},
		{"等长篡改", "abd", nil, nil, ErrIntegrity, 1},
		{"回读截断", "ab", nil, nil, ErrIntegrity, 1},
		{"成功上传后数据库回滚", "abc", nil, nil, nil, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &moveClient{testClient: testClient{data: []byte(tc.received)}, putErr: tc.putErr, getErr: tc.getErr}
			s, err := New("mysql", obj.Bucket, obj.Region, "test", client)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			cleanup, err := s.uploadAndVerify(ctx, obj, data)
			cancel()
			if !errors.Is(err, tc.want) || cleanup == nil || client.reads != tc.reads || client.key != obj.Key || len(client.removed) != 0 {
				t.Fatal("上传、完整回读或延迟清理不符合预期", err)
			}
			cleanup()
			cleanup()
			if len(client.removed) != 1 || client.removed[0] != obj.Key || !client.bounded {
				t.Fatal("必须以独立限时上下文仅清理本次上传一次")
			}
		})
	}
}
