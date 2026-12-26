package share

import (
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestGuestScope(t *testing.T) {
	rows := []guestRow{
		{ID: "a", Kind: "folder", Title: "公共目录", Version: 1},
		{ID: "b", ParentID: "a", Kind: "doc"},
		{ID: "c", ParentID: "b", Kind: "doc"},
		{ID: "d", ParentID: "c", Kind: "doc", Version: 1, Title: "公开文档"},
	}
	items, err := guestItems(rows)
	if err != nil || len(items) != 2 || items[1].ParentID != "a" {
		t.Fatalf("未正确提升可见子文档 %#v %v", items, err)
	}
	single, err := guestItems(rows[3:])
	if err != nil || len(single) != 1 || single[0].ParentID != "" {
		t.Fatal("单篇泄露父级")
	}
	if _, err := guestItems(rows[:3]); err == nil {
		t.Fatal("没有发布文档时应停止分享")
	}
}

func TestGuestSecretsAndImages(t *testing.T) {
	if !validSecret(strings.Repeat("f", 64)) {
		t.Fatal("无法识别受支持的令牌")
	}
	for _, s := range []string{"", strings.Repeat("a", 32), strings.Repeat("!", 64), strings.Repeat("b", 65)} {
		if validSecret(s) {
			t.Fatal("不应接受格式错误的令牌")
		}
	}
	if !isInlineImage("image/png") || isInlineImage("image/svg+xml") || isInlineImage("text/html") {
		t.Fatal("只允许受支持的位图")
	}
}

func TestPasswordWindow(t *testing.T) {
	var w passwordWindow
	var wg sync.WaitGroup
	var accepted atomic.Int32
	for range 35 {
		wg.Go(func() {
			if w.allow("127.0.0.1:123") {
				accepted.Add(1)
			}
		})
	}
	wg.Wait()
	if accepted.Load() != 20 || w.allow("127.0.0.1:234") || !w.allow("127.0.0.2:123") {
		t.Fatal("密码限流未按来源生效")
	}
}
