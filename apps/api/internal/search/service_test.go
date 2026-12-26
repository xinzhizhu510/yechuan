package search

import (
	"slices"
	"testing"
)

func TestMatchesStayInsideVersion(t *testing.T) {
	tree := nodeTree{
		"outer":   {BookID: "book", Published: 1, PublishedTitle: "公共目录", ParentID: "foreign"},
		"parent":  {BookID: "book", ParentID: "outer", Draft: 1, DraftTitle: "隐藏父文档"},
		"foreign": {BookID: "other", Published: 1, PublishedTitle: "其他文集"},
	}
	n := node{ID: "active", BookID: "book", ParentID: "parent", Kind: "doc", Draft: 2, DraftTitle: "私有修订", Published: 1, PublishedTitle: "公开标题"}
	for _, tc := range []struct {
		input, source string
		count         int
		first         string
	}{
		{"共用", "all", 2, "draft"},
		{"修订", "all", 1, "draft"},
		{"共用", "published", 1, "published"},
		{"公开标题", "all", 1, "published"},
		{"共用 -私有", "all", 1, "published"},
		{"冬季 夏季", "all", 0, ""},
		{"私有 夏季", "all", 0, ""},
		{"公开标题", "draft", 0, ""},
		{"隐藏父文档", "published", 0, ""},
		{"其他文集", "all", 0, ""},
	} {
		q := mustQuery(t, tc.input, "all")
		q.source = tc.source
		bodies := map[versionKey]evidence{
			{"active", 1}: q.inspect("共用词 夏季", true),
			{"active", 2}: q.inspect("第一行\n共用词 冬季", true),
		}
		h, ok := tree.lookup(q, n, "资料库", bodies)
		if ok != (tc.count > 0) || len(h.Matches) != tc.count {
			t.Fatalf("%+v 得到 %+v", tc, h)
		}
		if !ok {
			continue
		}
		if h.Matches[0].Source != tc.first || h.Title != h.Matches[0].Title {
			t.Errorf("错误的标题或版本顺序 %+v", h)
		}
		if tc.first == "published" && (!slices.Equal(h.Path, []string{"公共目录"}) || h.Title != "公开标题") {
			t.Errorf("发布版路径不应含草稿 %+v", h)
		}
		if tc.first == "draft" && (!slices.Equal(h.Path, []string{"公共目录", "隐藏父文档"}) || h.Title != "私有修订") {
			t.Errorf("草稿缺少可见路径 %+v", h)
		}
	}
}

func TestSearchOrderAndPagination(t *testing.T) {
	hits := []hit{
		{NodeID: "d", Matches: []match{{Field: "path"}}},
		{NodeID: "c", Matches: []match{{Field: "body"}}},
		{NodeID: "b", Matches: []match{{Field: "title"}}},
		{NodeID: "a", Matches: []match{{Field: "body"}, {Field: "title"}}},
	}
	for i, id := range []string{"a", "b", "c", "d"} {
		page := paginate(slices.Clone(hits), query{page: i + 1, size: 1})
		if page.Total != 4 || page.Page != i+1 || page.PageSize != 1 || len(page.Items) != 1 || page.Items[0].NodeID != id {
			t.Errorf("第 %d 页 %+v", i+1, page)
		}
	}
	past := paginate(hits, query{page: 2147483647, size: 50})
	if past.Items == nil || len(past.Items) > 0 || past.Total != 4 {
		t.Errorf("越界必须返回空数组和真实总数 %+v", past)
	}
}
