package library

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestReplaceRequest(t *testing.T) {
	var in previewRequest
	if err := json.Unmarshal([]byte(`{"find":"源","replace":"","scope":"body","page":1,"pageSize":20}`), &in); err != nil {
		t.Fatal(err)
	}
	if err := in.validate(); err != nil {
		t.Fatal(err)
	}
	id := strings.Repeat("a", 32)
	for _, change := range []func(*previewRequest){
		func(r *previewRequest) { r.Find = "" },
		func(r *previewRequest) { r.Replace = nil },
		func(r *previewRequest) { r.Replace = &r.Find },
		func(r *previewRequest) { r.Find = "跨\n行" },
		func(r *previewRequest) { r.Find = "a\x00b" },
		func(r *previewRequest) { r.Find = strings.Repeat("界", 257) },
		func(r *previewRequest) { r.Scope = "published" },
		func(r *previewRequest) { r.Page = 0 },
		func(r *previewRequest) { r.PageSize = 21 },
		func(r *previewRequest) { r.BookIDs = []string{"invalid"} },
		func(r *previewRequest) { r.BookIDs = []string{id, id} },
	} {
		bad := in
		change(&bad)
		if err := bad.validate(); err == nil {
			t.Errorf("未拒绝无效参数 %+v", bad)
		}
	}
}

func TestReplaceDiff(t *testing.T) {
	next := "🌱"
	r := replacement{Find: "C++_%", Replace: &next, Scope: "all"}
	p, err := r.plan("C++_% 方案", "不变\r\nC++_% C++_%\r\nc++_%\nC++_%")
	if err != nil {
		t.Fatal(err)
	}
	if p.title != "🌱 方案" || p.body != "不变\r\n🌱 🌱\r\nc++_%\n🌱" || p.count != 4 {
		t.Fatal(p)
	}
	if !reflect.DeepEqual(p.changes, []lineChange{
		{Field: "title", Line: 1, Before: "C++_% 方案", After: "🌱 方案"},
		{Field: "body", Line: 2, Before: "C++_% C++_%\r", After: "🌱 🌱\r"},
		{Field: "body", Line: 4, Before: "C++_%", After: "🌱"},
	}) {
		t.Fatal(p.changes)
	}
	next = ""
	r.Scope = "body"
	p, err = r.plan("C++_%", "C++_%")
	if err != nil || p.body != "" || p.title != "C++_%" || p.count != 1 {
		t.Fatal(p, err)
	}
	r.Scope = "title"
	p, err = r.plan("C++_% 方案", "C++_%")
	if err != nil || p.title != "方案" || p.body != "C++_%" || p.count != 1 {
		t.Fatal(p, err)
	}
}

func TestReplaceBlocksIncompleteDiff(t *testing.T) {
	next := "y"
	r := replacement{Find: "x", Replace: &next, Scope: "all"}
	for _, body := range []string{"", strings.Repeat("x\n", 501), strings.Repeat("x", 32769)} {
		if _, err := r.plan("标题", body); err == nil {
			t.Errorf("未拒绝无效变更，正文 %d 字节", len(body))
		}
	}
	if _, err := r.plan("标题", strings.Repeat("x\n", 500)); err != nil {
		t.Fatal(err)
	}
	next = ""
	if _, err := r.plan("x", "x"); err == nil {
		t.Error("不应生成空标题")
	}
	next = strings.Repeat("y", 256)
	if _, err := r.plan("x", "x"); err == nil {
		t.Error("不应生成超长标题")
	}
	if _, err := r.plan("标题", strings.Repeat("x", 1<<20)); err == nil || !strings.Contains(err.Error(), "1 MiB") {
		t.Error("应先拦截膨胀的正文", err)
	}
}

func TestPreviewProof(t *testing.T) {
	key := previewKey{42}
	now := time.Unix(1700000000, 0)
	next := "新"
	in := applyRequest{BookID: "文集", NodeID: "文档", Version: 1, replacement: replacement{Find: "原", Replace: &next, Scope: "all"}}
	in.Token = key.issue("一", in, now)
	if !key.valid("一", in, now.Add(14*time.Minute)) {
		t.Fatal("有效预览被拒绝")
	}
	if key.valid("一", in, now.Add(15*time.Minute)) || key.valid("二", in, now) || (previewKey{43}).valid("一", in, now) {
		t.Fatal("预览过期或被其他用户或进程复用")
	}
	for _, change := range []func(*applyRequest){
		func(r *applyRequest) { r.BookID += "另" },
		func(r *applyRequest) { r.NodeID += "另" },
		func(r *applyRequest) { r.Version++ },
		func(r *applyRequest) { r.Find += "另" },
		func(r *applyRequest) { r.Replace = &r.Find },
		func(r *applyRequest) { r.Scope = "body" },
		func(r *applyRequest) { r.Token = "" },
	} {
		bad := in
		change(&bad)
		if key.valid("一", bad, now) {
			t.Error("变更后未要求重新预览")
		}
	}
}
