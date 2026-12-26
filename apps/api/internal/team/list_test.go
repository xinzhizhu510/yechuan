package team

import "testing"

func TestListQuery(t *testing.T) {
	for raw, want := range map[string]listQuery{
		"":                                {},
		"keyword=+%E6%9E%97%26%E6%BA%AA+": {Page: 1, Size: 20, Keyword: "林&溪"},
		"page=2147483647&pageSize=100":    {Page: 2147483647, Size: 100},
		"pageSize=1":                      {Page: 1, Size: 1},
	} {
		got, err := parseListQuery(raw)
		if err != nil || got != want {
			t.Errorf("parseListQuery(%q) = %+v, %v, want %+v", raw, got, err, want)
		}
	}
	for _, raw := range []string{"page=", "page=-1", "page=0", "page=1.5", "page=2147483648", "page=1&page=2", "pageSize=0", "pageSize=101", "pageSize=1&pageSize=20", "keyword=x&keyword=y", "keyword=%ZZ"} {
		if _, err := parseListQuery(raw); err == nil {
			t.Errorf("无效查询未被拒绝 %q", raw)
		}
	}
}

func TestListResponseKeepsLegacyContract(t *testing.T) {
	page := pageResponse[string]{Items: []string{"林溪"}}
	items, err := listResponse(page, nil)
	if legacy, ok := items.([]string); err != nil || !ok || len(legacy) != 1 {
		t.Fatalf("未分页响应应保留数组格式，实际为 %T，%v", items, err)
	}
	page.Page, page.PageSize, page.Total = 1, 20, 1
	data, err := listResponse(page, nil)
	if paged, ok := data.(pageResponse[string]); err != nil || !ok || paged.Total != 1 {
		t.Fatalf("分页响应缺失统计数据，实际为 %T，%v", data, err)
	}
}
