package library

import (
	"context"
	"strings"
	"testing"

	"yechuan/internal/core"
)

func TestExternalDirectoryRestriction(t *testing.T) {
	items := []node{
		{ID: "outside", Kind: "folder"},
		{ID: "inside", ParentID: "outside", Kind: "folder"},
		{ID: "doc", ParentID: "inside", Kind: "doc"},
		{ID: "child", ParentID: "doc", Kind: "folder"},
		{ID: "trash", ParentID: "inside", Kind: "doc", Deleted: true},
		{ID: "sibling", ParentID: "outside", Kind: "doc"},
	}
	book, err := restrictExternal(service{role: "editor"}, items, []string{"inside", "child"})
	if err != nil {
		t.Fatal(err)
	}
	if got := book.Tree(); len(got) != 3 || got[0].ParentID != "" || got[2].ParentID != "doc" {
		t.Fatalf("授权树泄露父节点或重复子树：%+v", got)
	}
	for _, id := range []string{"", "outside", "sibling", "trash", "unknown"} {
		if book.Check(id) == nil {
			t.Errorf("越界目标 %q", id)
		}
		if _, err = book.Document(context.Background(), id, 0); err == nil {
			t.Fatalf("越界正文 %s", id)
		}
		if _, err = book.History(context.Background(), id); err == nil {
			t.Fatalf("越界历史 %s", id)
		}
	}
	for _, id := range []string{"unknown", "doc", "trash"} {
		if _, err = restrictExternal(service{}, items, []string{id}); err == nil {
			t.Errorf("误把无效目录 %s 作为授权", id)
		}
	}
	items[2].ParentID = "outside"
	book, err = restrictExternal(service{}, items, []string{"inside"})
	if err != nil || book.Check("doc") == nil || book.Check("child") == nil {
		t.Fatalf("移出的文档及其子树仍可见 %v", err)
	}
	book, err = restrictExternal(service{}, items, []string{""})
	if err != nil || book.Check("") != nil || book.Check("trash") == nil || len(book.Tree()) != 5 {
		t.Fatalf("文集根授权不正确 %v", err)
	}
}

func TestExternalReaderAndApproval(t *testing.T) {
	n := node{ID: "article", Kind: "doc", Version: 4, Published: 2}
	b, err := restrictExternal(service{role: "reader"}, []node{n}, []string{""})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.CheckChange(n.ID, 4, true); err == nil {
		t.Fatal("读者能申请发布")
	}
	if _, err = b.Document(context.Background(), n.ID, 3); err == nil {
		t.Fatal("读者可以指定其他历史版本")
	}
	if _, err = b.History(context.Background(), n.ID); err == nil {
		t.Fatal("读者可以读取编辑历史")
	}
	b.s.role = "editor"
	if _, err = b.CheckChange(n.ID, 3, false); err == nil {
		t.Fatal("旧版本仍可修改")
	}
	for _, tt := range []struct {
		review, publish bool
		want            string
	}{{true, true, "submit"}, {false, true, "publish"}, {true, false, "update"}} {
		b.s.review = tt.review
		if got, err := b.CheckChange(n.ID, 4, tt.publish); err != nil || got != tt.want {
			t.Fatalf("审核模式 %v 结果 %s %v", tt.review, got, err)
		}
	}
	n.Pending = 2
	b.byID[n.ID] = n
	if _, err = b.CheckChange(n.ID, 4, true); err == nil {
		t.Fatal("覆盖待审快照")
	}
	if _, err = b.CheckChange(n.ID, 4, false); err != nil {
		t.Fatal("待审期间仍应允许版本更新")
	}
}

func TestExternalScopedAssets(t *testing.T) {
	book := core.ID()
	prev := "[旧附件](/api/books/" + book + "/assets/" + core.ID() + ")"
	other := "[新附件](/api/books/" + book + "/assets/" + core.ID() + ")"
	input := prev + "\n![图](attachment:1)\n[下载](attachment:2)\n[另存](attachment:1)"
	got, ids, err := externalReferences(book, prev, input, 2)
	if err != nil || len(ids) != 2 || !strings.HasPrefix(got, prev) || strings.Count(got, ids[0]) != 2 || !strings.Contains(got, ids[1]) {
		t.Fatalf("绑定失败 %q %v", got, err)
	}
	for _, tt := range []struct {
		body  string
		count int
	}{
		{other, 0}, {prev + other, 0}, {"无引用", 1}, {"[坏引用](attachment:0)", 1}, {"[坏引用](attachment:2)", 1}, {"[坏引用](attachment:1)", 0}, {"    [代码](attachment:1)", 1},
	} {
		if _, _, err := externalReferences(book, prev, tt.body, tt.count); err == nil {
			t.Errorf("错误接受附件 %s", tt.body)
		}
	}
}
