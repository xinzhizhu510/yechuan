package library

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestPublicationSnapshot(t *testing.T) {
	t.Parallel()
	editor := service{role: "editor", review: true}
	manager := service{role: "owner", review: true}
	draft := node{Kind: "doc", Version: 3, Published: 2}
	if _, err := editor.publication(draft, "publish"); err == nil {
		t.Fatal("不能绕过审核直接发布")
	}
	submitted, err := editor.publication(draft, "submit")
	if err != nil || submitted.Pending != 3 || submitted.Published != 2 {
		t.Fatalf("提交时不能替换旧发布版: %+v %v", submitted, err)
	}
	submitted.Version = 4
	if _, err := editor.publication(submitted, "submit"); err == nil {
		t.Fatal("不能覆盖待审快照")
	}
	approval := mutation{Action: "approve", Version: 3, Target: 3}
	if err := manager.authorize(submitted, approval); err != nil {
		t.Fatal(err)
	}
	if err := editor.authorize(submitted, approval); err == nil {
		t.Fatal("普通编辑不能审核")
	}
	if err := manager.authorize(submitted, mutation{Action: "approve", Version: 4, Target: 4}); err == nil {
		t.Fatal("不能审核未提交的草稿")
	}
	approved, err := manager.publication(submitted, "approve")
	if err != nil || approved.Pending != 0 || approved.Published != 3 || approved.Version != 4 {
		t.Fatalf("只应发布提交时的版本: %+v %v", approved, err)
	}
	if err := manager.authorize(approved, approval); err == nil {
		t.Fatal("不得重复通过审核")
	}
	rejected, err := manager.publication(submitted, "reject")
	if err != nil || rejected.Pending != 0 || rejected.Published != 2 || rejected.Version != 4 {
		t.Fatalf("驳回不得覆盖草稿或已发布版本: %+v %v", rejected, err)
	}
	withdrawn, err := manager.publication(submitted, "withdraw")
	if err != nil || !withdrawn.Withdrawn || withdrawn.Pending != 0 || withdrawn.Published != 0 || withdrawn.Version != 4 {
		t.Fatalf("撤下时取消待审快照且保留草稿: %+v %v", withdrawn, err)
	}
	editor.review = false
	direct, err := editor.publication(withdrawn, "publish")
	if err != nil || direct.Withdrawn || direct.Published != 4 || direct.Pending != 0 {
		t.Fatalf("直接发布失败: %+v %v", direct, err)
	}
}

func TestPermissionsAndVersions(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		role, action string
		version      int
		deleted, ok  bool
	}{
		{"reader", "star", 2, false, true},
		{"reader", "save", 2, false, false},
		{"editor", "save", 1, false, false},
		{"editor", "save", 2, false, true},
		{"editor", "withdraw", 2, false, false},
		{"admin", "withdraw", 2, false, true},
		{"editor", "delete", 2, false, false},
		{"owner", "delete", 2, false, true},
		{"admin", "restore", 2, true, true},
		{"admin", "restore", 2, false, false},
		{"owner", "publish", 2, true, false},
		{"owner", "move", 2, true, false},
		{"owner", "copy", 1, false, false},
	} {
		s := service{role: tc.role}
		err := s.authorize(node{Version: 2, Deleted: tc.deleted}, mutation{Action: tc.action, Version: tc.version})
		if (err == nil) != tc.ok {
			t.Errorf("%+v 结果错误: %v", tc, err)
		}
	}
}

func TestReaderProjection(t *testing.T) {
	t.Parallel()
	items := readerTree([]node{
		{ID: "folder", Kind: "folder", Published: 1},
		{ID: "hidden", ParentID: "folder"},
		{ID: "nested", ParentID: "hidden"},
		{ID: "child", ParentID: "nested", Published: 2},
		{ID: "draft"},
		{ID: "visible", ParentID: "draft", Published: 1},
	})
	if len(items) != 3 || items[1].ParentID != "folder" || items[2].ParentID != "" || items[1].Position != 2 {
		t.Fatalf("隐藏父文档时应提升可见子项: %+v", items)
	}
	for _, n := range items {
		if n.ID == "draft" || n.ID == "hidden" || n.ID == "nested" {
			t.Fatal("出现未发布文档")
		}
	}
	payload, err := json.Marshal(items)
	if err != nil || strings.Contains(string(payload), "body") {
		t.Fatalf("目录不应夹带正文: %s %v", payload, err)
	}
}

func TestTreeChanges(t *testing.T) {
	t.Parallel()
	parent := node{ID: "a", Kind: "doc"}
	first := node{ID: "b", Kind: "folder", ParentID: "a"}
	last := node{ID: "c", Kind: "doc", ParentID: "a"}
	tree := activeTree([]node{parent, first, {ID: "deleted", ParentID: "a", Deleted: true}, last, {ID: "d", ParentID: "b"}})
	for _, id := range []string{"a", "b", "d", "deleted", "another-book"} {
		if err := tree.checkParent("a", id); err == nil {
			t.Errorf("不应允许移动至 %s", id)
		}
	}
	for _, id := range []string{"", "a", "c"} {
		if err := tree.checkParent("b", id); err != nil {
			t.Errorf("应允许放入 %q: %v", id, err)
		}
	}
	branch := tree.branch(parent)
	if len(branch) != 4 || branch[3].ID != "d" {
		t.Errorf("删除和复制需要完整子树，排除独立删除项: %+v", branch)
	}
	if n, err := tree.neighbor(first, "down"); err != nil || n.ID != last.ID {
		t.Error("下移应跳过回收站项")
	}
	if n, err := tree.neighbor(last, "up"); err != nil || n.ID != first.ID {
		t.Error("上移应跳过回收站项")
	}
	if _, err := tree.neighbor(last, "down"); err == nil {
		t.Error("末项不能继续下移")
	}
}

func TestValidateDocument(t *testing.T) {
	t.Parallel()
	for _, tc := range []newNode{
		{Kind: "folder", Title: "目录", Body: "正文"},
		{Kind: "doc", Title: ""},
		{Kind: "doc", Title: "第一行\n第二行"},
		{Kind: "doc", Title: strings.Repeat("川", 256)},
		{Kind: "doc", Title: "正文", Body: strings.Repeat("a", 1<<20+1)},
		{Kind: "photo", Title: "图片"},
	} {
		if err := validate(tc.Kind, tc.Title, tc.Body); err == nil {
			t.Errorf("文档校验未生效，类型 %s 标题 %q", tc.Kind, tc.Title)
		}
	}
	copied := copyTitle(strings.Repeat("🌱", 255))
	if !utf8.ValidString(copied) || utf8.RuneCountInString(copied) != 255 || !strings.HasSuffix(copied, "（副本）") {
		t.Fatal("副本长标题需保留完整字符")
	}
}
