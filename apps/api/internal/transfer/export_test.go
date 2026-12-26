package transfer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestExportScope(t *testing.T) {
	for _, edit := range []bool{false, true} {
		meta := exportMetadata{CanEdit: edit}
		for _, scope := range []string{"", "published", "latest", "history", "draft"} {
			want := scope == "" || scope == "published" || (scope == "latest" && edit)
			if err := meta.authorize(scope); (err == nil) != want {
				t.Errorf("版本 %q 编辑权限 %t，得到 %v", scope, edit, err)
			}
		}
	}
}

func TestExportRoundTrip(t *testing.T) {
	ctx := t.Context()
	bookID := strings.Repeat("a", 32)
	docID := strings.Repeat("b", 32)
	assetID := strings.Repeat("c", 32)
	hiddenID := strings.Repeat("d", 32)
	docTarget := "#book/" + bookID + "/" + docID
	fileTarget := "/api/books/" + bookID + "/assets/" + assetID
	info := exportMetadata{Name: "前端：基础", Description: "团队知识库 🌿"}
	// 节点按 position 返回时子节点可能先于父级，且中间的两层文档已下线。
	nodes := []exportNode{
		{ID: "entry", ParentID: hiddenID, Kind: "doc", Title: "入口"},
		{ID: "root", Kind: "folder", Title: "目录"},
		{ID: docID, ParentID: "entry", Kind: "doc", Title: "示例 (一)#1"},
		{ID: "last", ParentID: "root", Kind: "doc", Title: "结尾"},
	}
	parents := func(_ context.Context, ids []string) (map[string]string, error) {
		return map[string]string{ids[0]: map[string]string{hiddenID: "ancestor", "ancestor": "root"}[ids[0]]}, nil
	}
	plan, err := planExport(ctx, info, nodes, parents)
	if err != nil {
		t.Fatal(err)
	}
	const name = "清单 (1)#2&3%.md"
	if err := plan.addMedia([]exportAsset{{ID: assetID, Name: name}, {ID: "other", Name: name}}); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf("[示例](%s)\n\n[附件][ref]\n\n[ref]: %s\n\n[下线](#book/%s/%s)\n\n[外部](https://example.org/path)\n\n`[代码](%s)`", docTarget, fileTarget, bookID, hiddenID, docTarget)
	payload := []byte{0, 1, 2, 0xff}
	stream := func(_ context.Context, assets bool, write func(string, []byte) error) error {
		var items map[string][]byte
		if assets {
			items = map[string][]byte{assetID: payload, "other": []byte("同名附件")}
		} else {
			items = map[string][]byte{
				"entry": []byte(body), docID: []byte("示例正文"),
				"last": []byte("[另一份](/api/books/" + bookID + "/assets/other)"),
			}
		}
		for id, data := range items {
			if err := write(id, data); err != nil {
				return err
			}
		}
		return nil
	}
	file, err := plan.pack(ctx, bookID, stream)
	if err != nil {
		t.Fatal(err)
	}
	if file.MediaType != "application/zip" || file.Name != info.Name+"-页川-发布版.zip" {
		t.Fatalf("压缩包响应异常 %q %q", file.Name, file.MediaType)
	}
	a, err := parseArchive(ctx, file.Name, file.Data)
	if err != nil {
		t.Fatal(err)
	}
	if a.Name != info.Name || a.Description != info.Description || a.Format != "yechuan" || len(a.Entries) != 4 || len(a.Issues) != 0 {
		t.Fatalf("重新导入的清单不完整，节点 %d，问题 %v", len(a.Entries), a.Issues)
	}
	for i, want := range []int{-1, 0, 1, 0} {
		if a.Entries[i].Parent != want {
			t.Fatalf("节点 %d 的上级有误", i)
		}
	}
	if a.Entries[0].Kind != "folder" || a.Entries[2].Body != "示例正文" || a.Entries[3].Title != "结尾" {
		t.Fatal("未保留目录或同级顺序")
	}
	gotBody := a.Entries[1].Body
	for _, want := range []string{"[下线](#)", "[外部](https://example.org/path)", "`[代码](" + docTarget + ")`", "%28", "%29", "%23", "%20"} {
		if !strings.Contains(gotBody, want) {
			t.Errorf("转换后正文缺少 %q", want)
		}
	}
	if strings.Contains(gotBody, hiddenID) || strings.Contains(gotBody, fileTarget) || strings.Count(gotBody, docTarget) != 1 {
		t.Fatal("链接引用错误或泄露不可见节点")
	}
	decoded, err := url.PathUnescape(gotBody)
	if err != nil || !strings.Contains(decoded, "[示例]("+a.Entries[2].Path+")") || !strings.Contains(decoded, "[ref]: "+plan.media[assetID]) {
		t.Fatal("相对路径未指向清单中的文件")
	}
	if len(a.Files) != 6 || !bytes.Equal(a.Files[plan.media[assetID]], payload) || string(a.Files[plan.media["other"]]) != "同名附件" {
		t.Fatal("同名附件丢失或损坏")
	}
	newBook := strings.Repeat("e", 32)
	imported, err := buildPlan(ctx, a, file.Name, "digest", newBook)
	if err != nil {
		t.Fatal(err)
	}
	if len(imported.report.Issues) != 0 || len(imported.assets) != 2 || len(imported.nodes) != 4 {
		t.Fatalf("回导异常，问题 %v", imported.report.Issues)
	}
	ref := imported.nodes[1].Body
	if !strings.Contains(ref, "#book/"+newBook+"/"+imported.nodes[2].ID) ||
		!strings.Contains(ref, "/api/books/"+newBook+"/assets/"+imported.assets[0].ID) ||
		imported.assets[0].File.Name != name || !bytes.Equal(imported.assets[0].File.Data, payload) {
		t.Fatal("回导未重建文档或附件引用")
	}
}

func TestExportSafety(t *testing.T) {
	for _, original := range []string{"CON", "NUL.md", "LPT3.md", "Com².txt", "X./..\\file:*?<>\n\"|\u202e", ".DS_Store", "...", strings.Repeat("汉", 80)} {
		name := exportName(original, 100)
		if name == "" || len(name) > 100 || !utf8.ValidString(name) || strings.ContainsAny(name, "/\\:*?<>\"|") || strings.IndexFunc(name, unsafeRune) >= 0 || strings.Trim(name, ". ") != name || original == name {
			t.Errorf("未处理危险文件名 %q", name)
		}
	}
	ctx := t.Context()
	first := exportNode{Kind: "doc", ID: "first", Title: "第一篇"}
	nodes := []exportNode{first}
	for i := 1; i <= maxArchiveDepth; i++ {
		nodes = append(nodes, exportNode{ID: fmt.Sprint(i), ParentID: nodes[i-1].ID, Kind: "doc", Title: first.Title})
	}
	valid, err := planExport(ctx, exportMetadata{}, nodes[:maxArchiveDepth], nil)
	if err != nil || valid.docs["first"] == valid.docs["1"] {
		t.Fatal("同名文章路径冲突或层级边界有误")
	}
	for _, invalid := range [][]exportNode{
		{}, nodes, make([]exportNode, maxArchiveNodes+1),
		{{ID: "x", ParentID: "x", Kind: "doc"}},
		{{ID: "x", Kind: "doc", Size: maxExpandedSize + 1}},
	} {
		if _, err := planExport(ctx, exportMetadata{}, invalid, nil); err == nil {
			t.Fatal("应拒绝导出异常目录、空文集或超限文集")
		}
	}
	if valid.addMedia(make([]exportAsset, maxArchiveFiles)) == nil || valid.addMedia([]exportAsset{{Size: 5<<20 + 1}}) == nil {
		t.Fatal("应拒绝超出数量或大小上限的附件")
	}
	valid.size = maxExpandedSize - 1
	if valid.addMedia([]exportAsset{{Size: 2}}) == nil {
		t.Fatal("应合并文档和资源大小计算解压后总量")
	}
}

func TestExportNoPartialResult(t *testing.T) {
	ctx := t.Context()
	plan, err := planExport(ctx, exportMetadata{}, []exportNode{{ID: "one", Kind: "doc"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, stream := range []exportStream{
		func(context.Context, bool, func(string, []byte) error) error { return io.ErrUnexpectedEOF },
		func(context.Context, bool, func(string, []byte) error) error { return nil },
		func(_ context.Context, _ bool, write func(string, []byte) error) error { return write("two", nil) },
	} {
		if f, err := plan.pack(ctx, "book", stream); err == nil || len(f.Data) > 0 {
			t.Fatal("流中断、数据缺失或读取范围错误时不可返回半包")
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	b := &exportBuffer{ctx: cancelled}
	if _, err := b.Write([]byte("test")); !errors.Is(err, context.Canceled) {
		t.Fatal("未响应取消")
	}
}
