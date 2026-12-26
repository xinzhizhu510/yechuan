package team

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"yechuan/internal/core"
)

func TestFolderFields(t *testing.T) {
	id := core.ID()
	raw := "  mode:smart kind:doc \"Vue  3\" C++ -示例 🌱 "
	input := folderFields{Name: "  我关注的组件  ", Text: raw, BookID: id}
	if err := input.validate(); err != nil || input.Name != "我关注的组件" || input.Text != strings.TrimSpace(raw) {
		t.Fatalf("未保留搜索条件 %v", err)
	}
	value := folderValues(input)
	if value.BookID == nil || *value.BookID != id {
		t.Fatal("限定文集丢失")
	}
	all := folderFields{Name: strings.Repeat("页", 64), Text: strings.Repeat("🌱", 256)}
	if err := all.validate(); err != nil || folderValues(all).BookID != nil {
		t.Fatalf("应允许全部文集和四字节字符 %v", err)
	}
	for _, bad := range []folderFields{
		{Name: "  ", Text: "组件"},
		{Name: strings.Repeat("页", 65), Text: "组件"},
		{Name: "a\nb", Text: "组件"},
		{Name: "文集", Text: "  "},
		{Name: "文集", Text: "页\x00川"},
		{Name: "文集", Text: strings.Repeat("页", 257)},
		{Name: "文集", Text: "组件", BookID: "../"},
	} {
		if bad.validate() == nil {
			t.Error("非法智能文件夹条件被接受")
		}
	}
}

func TestFolderContract(t *testing.T) {
	var change folderChange
	req := httptest.NewRequest("POST", "/", strings.NewReader(`{"action":"update","version":7,"name":"组件","text":"mode:pinyin zj","bookId":""}`))
	if err := core.Decode(req, &change); err != nil || change.Action != "update" || change.Version != 7 || change.Name != "组件" || change.Text != "mode:pinyin zj" {
		t.Fatalf("修改请求解析失败 %v", err)
	}
	for _, raw := range []string{
		`{"name":"组件","text":"zj","userId":"123"}`,
		`{"name":"组件","text":"zj","slot":8}`,
		`{"name":"组件","text":"zj","body":"正文"}`,
	} {
		req = httptest.NewRequest("POST", "/", strings.NewReader(raw))
		if core.Decode(req, &folderFields{}) == nil {
			t.Error("拒绝客户端指定所有者、存储槽位和查询结果")
		}
	}
	view := folderView{ID: "abc", Name: change.Name, Text: change.Text, Version: 7}
	encoded, err := json.Marshal(view)
	if err != nil || string(encoded) != `{"id":"abc","name":"组件","text":"mode:pinyin zj","bookId":"","version":7}` {
		t.Fatalf("响应应仅包含文件夹名称、查询条件及标识和版本 %v", err)
	}
}
