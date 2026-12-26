package transfer

import (
	"strings"
	"testing"

	"yechuan/internal/core"
)

func TestDraftCopyRebuildsOnlySelectedTargets(t *testing.T) {
	source, target, doc, photo := core.ID(), core.ID(), core.ID(), core.ID()
	p, err := planExport(t.Context(), exportMetadata{}, []exportNode{
		{Kind: "folder", ID: "parent", Title: "目录"},
		{Kind: "doc", ID: doc, ParentID: "parent", Title: "第一篇"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	files := []exportAsset{{ID: photo, Name: "其他文档上传.txt"}}
	c := p.newDraftCopy(source, target, files)
	path := "/api/books/" + source + "/assets/" + photo
	self := "#book/" + source + "/" + doc
	body := "[本文](" + self + ") [未选中](#book/" + source + "/never) [附件](" + path + ") [另一个空间](?space=a#book/b/c) [站外](https://example.org) `[示例](" + self + ")`"
	if err = c.addBody(doc, []byte(body)); err != nil {
		t.Fatal(err)
	}
	if err = c.addFile(photo, []byte("内容")); err != nil {
		t.Fatal(err)
	}
	n := c.nodes[1]
	if c.missing != 2 || len(c.files) != 1 || c.files[0].NodeID != n.ID || c.files[0].ID == photo || n.ParentID != c.nodes[0].ID || n.ID == doc {
		t.Fatal("副本应重建父级、资源与文档身份")
	}
	for _, part := range []string{"[本文](#book/" + target + "/" + n.ID + ")", "[附件](/api/books/" + target + "/assets/" + c.files[0].ID + ")", "[未选中](#)", "[另一个空间](#)", "[站外](https://example.org)", "`[示例](" + self + ")`"} {
		if !strings.Contains(n.Body, part) {
			t.Errorf("正文缺少 %q", part)
		}
	}
}
