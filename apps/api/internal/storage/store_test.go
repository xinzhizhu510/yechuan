package storage

import (
	"context"
	"crypto/sha256"
	"errors"
	"strings"
	"testing"
)

type testClient struct {
	data    []byte
	reads   int
	removed []string
}

func (c *testClient) Put(ctx context.Context, key string, data []byte) error {
	if key == "failure" {
		return errors.New("模拟写失败")
	}
	return ctx.Err()
}
func (c *testClient) Get(ctx context.Context, key string, size int64) ([]byte, error) {
	c.reads++
	return c.data, ctx.Err()
}
func (c *testClient) Remove(ctx context.Context, key string) error {
	c.removed = append(c.removed, key)
	return ctx.Err()
}

func TestReadLocationAndIntegrity(t *testing.T) {
	c := &testClient{data: []byte("abc")}
	s, err := New("mysql", "bucket", "region", "new", c)
	if err != nil {
		t.Fatal(err)
	}
	id := strings.Repeat("0", 32)
	sum := sha256.Sum256(c.data)
	obj := object{Kind: Asset, ID: id, Bucket: "bucket", Region: "region", Key: "old/team/assets/" + id + "/" + strings.Repeat("2", 32), Size: 3, Digest: sum[:]}
	ctx := t.Context()
	data, err := s.read(ctx, obj)
	if err != nil || string(data) != "abc" {
		t.Fatal("切换写入模式和前缀后应保留旧位置")
	}
	for _, change := range []func(*object){
		func(o *object) { o.Bucket = "different" }, func(o *object) { o.Region = "different" },
		func(o *object) { o.Key = "../" + o.Key }, func(o *object) { o.Size = 5<<20 + 1 }, func(o *object) { o.ID = strings.Repeat("1", 32) },
	} {
		invalid := obj
		change(&invalid)
		if _, err := s.read(ctx, invalid); err == nil {
			t.Fatal("不允许到其它位置取件")
		}
	}
	if c.reads != 1 {
		t.Fatal("位置检查必须先于云请求")
	}
	c.data = []byte("abd")
	if _, err := s.read(ctx, obj); !errors.Is(err, ErrIntegrity) {
		t.Fatal("未检测到等长篡改")
	}
	if _, err := (Store{}).read(ctx, obj); !errors.Is(err, ErrUnavailable) {
		t.Fatal("缺少凭据不可读出空文件")
	}
}

func TestCleanupOnlyOnConfirmedRollback(t *testing.T) {
	c := &testClient{}
	s, err := New("cos", "bucket", "region", "test", c)
	if err != nil {
		t.Fatal(err)
	}
	ctx := WithManager(t.Context(), &Manager{})
	for _, state := range []struct{ started, committed bool }{{true, true}, {true, false}, {false, false}} {
		_, b := Begin(ctx)
		b.target = &s
		b.files = []upload{{key: "one", data: []byte("data")}}
		if err := b.Upload(ctx); err != nil {
			t.Fatal(err)
		}
		b.files = append(b.files, upload{key: "never-attempted"})
		b.Finish(state.started, state.committed)
		if state.started && len(c.removed) > 0 {
			t.Fatal("提交成功或结果未定时禁止删除对象")
		}
	}
	if len(c.removed) != 1 || c.removed[0] != "one" {
		t.Fatal("只能删除已尝试写入的对象")
	}
	_, b := Begin(ctx)
	b.target = &s
	b.files = []upload{{key: "failure"}}
	if !errors.Is(b.Upload(ctx), ErrUnavailable) {
		t.Fatal("未上报云故障")
	}
	b.Finish(false, false)
	if len(c.removed) != 2 || c.removed[1] != "failure" {
		t.Fatal("上传响应异常时也需清理")
	}
	if _, b := Begin(t.Context()); b != nil {
		t.Fatal("默认 MySQL 无需启动云上传")
	}
}
