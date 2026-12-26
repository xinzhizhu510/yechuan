package comments

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"yechuan/internal/core"
)

func TestAnchorMatchesSavedUTF16Selection(t *testing.T) {
	body := "甲🌱乙\r\nA\u0301"
	for _, tc := range []struct {
		start, end int
		quote      string
		ok         bool
	}{
		{0, 1, "甲", true}, {1, 3, "🌱", true}, {1, 4, "🌱乙", true}, {3, 6, "乙\r\n", true},
		{6, 8, "A\u0301", true}, {0, 8, body, true}, {0, 1, "甲 ", false},
		{-1, 1, "甲", false}, {0, 2, "甲", false}, {2, 3, "🌱", false}, {1, 1, "", false},
		{5, 4, "乙", false}, {1, 9, "🌱乙", false}, {6, 8, "Á", false}, {0, 0, "甲", false},
	} {
		a := anchorInput{Start: &tc.start, End: &tc.end, Quote: tc.quote}
		if got := matchesAnchor(body, a); got != tc.ok {
			t.Errorf("UTF-16 选区 [%d,%d) 命中=%t", tc.start, tc.end, got)
		}
	}
	if matchesAnchor(body, anchorInput{Quote: "甲"}) {
		t.Fatal("缺少下标不应通过")
	}
	start := 0
	for _, n := range []int{500, 501} {
		end := 2 * n
		text := strings.Repeat("🌱", n)
		if matchesAnchor(text, anchorInput{Start: &start, End: &end, Quote: text}) != (n == 500) {
			t.Errorf("%d 字符的选区边界判定有误", n)
		}
	}
}

func TestTextValidation(t *testing.T) {
	for _, bad := range []string{"", " \n\t　", "内\x00容", strings.Repeat("🌱", 2001)} {
		if _, err := content(bad); err == nil {
			t.Fatal("不应接收无效评论")
		}
	}
	for _, text := range []string{"甲\n乙", "<b>作为纯文本</b>", strings.Repeat("🌱", 2000)} {
		if got, err := content("  " + text + " \t"); err != nil || got != text {
			t.Fatal("有效评论的正文发生变化")
		}
	}
}

func TestCommentFilters(t *testing.T) {
	q, err := parseFilter("", false)
	if err != nil || q.page != 1 || q.size != 20 || q.scope != "" {
		t.Fatal("缺省分页不正确")
	}
	q, err = parseFilter("scope=published&documentVersion=7&state=open&page=3&pageSize=100", false)
	if err != nil || q.scope != published || q.state != open || q.documentVersion != 7 || q.offset() != 200 {
		t.Fatal("讨论筛选丢失条件")
	}
	for _, bad := range []string{"page=", "page=0", "page=-1", "pageSize=101", "page=1&page=2", "state=closed", "state=", "scope=private", "scope=internal&scope=published", "documentVersion=0", "documentVersion=4294967296", "unknown=1", "page=%zz"} {
		if _, err := parseFilter(bad, false); err == nil {
			t.Errorf("不应接受 %s", bad)
		}
	}
	for _, bad := range []string{"scope=published", "state=open", "documentVersion=2"} {
		if _, err := parseFilter(bad, true); err == nil {
			t.Errorf("回复列表不支持 %s", bad)
		}
	}
}

func TestDiscussionScopeAndVersion(t *testing.T) {
	reader := repository{doc: document{Version: 7, Published: 5}}
	editor := reader
	editor.editor = true
	for _, tc := range []struct {
		r       repository
		scope   string
		version int
		ok      bool
	}{
		{reader, published, 5, true}, {reader, internal, 7, false}, {reader, published, 7, false},
		{editor, internal, 7, true}, {editor, published, 5, true}, {editor, internal, 5, false},
		{editor, published, 7, false}, {editor, internal, 0, false}, {editor, "", 7, false},
	} {
		if ok := tc.r.checkVersion(tc.scope, tc.version) == nil; ok != tc.ok {
			t.Errorf("版本校验错误 %v", tc)
		}
	}
}

func TestDiscussionActions(t *testing.T) {
	author := service{user: core.User{ID: "a"}}
	reader := service{user: core.User{ID: "b", Admin: true}}
	editor := service{user: core.User{ID: "c"}, repo: repository{editor: true}}
	for _, tc := range []struct {
		s             service
		state, action string
		version       int
		ok            bool
	}{
		{reader, open, addReply, 3, true}, {author, open, resolve, 3, true}, {editor, open, resolve, 3, true},
		{reader, open, resolve, 3, false}, {reader, resolved, reopen, 3, false}, {editor, resolved, reopen, 3, true},
		{author, resolved, reopen, 3, true}, {editor, open, reopen, 3, false}, {author, resolved, addReply, 3, false},
		{editor, resolved, resolve, 3, false}, {author, open, addReply, 2, false}, {editor, open, resolve, 0, false},
		{editor, open, "unknown", 3, false},
	} {
		row := threadRecord{AuthorID: "a", State: tc.state, Version: 3}
		if ok := tc.s.allow(row, tc.action, tc.version) == nil; ok != tc.ok {
			t.Errorf("讨论动作权限错误：%s %s %s", tc.s.user.ID, tc.state, tc.action)
		}
	}
}

func TestDiscussionDTO(t *testing.T) {
	now := time.Now().UTC()
	row := threadView{Record: threadRecord{NodeID: "private", AuthorID: "a", CreatedAt: now, UpdatedAt: now, State: open}}
	buf, err := json.Marshal(row.value())
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(buf, &obj); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]any{"anchor": nil, "resolvedAt": nil, "resolvedById": "", "resolvedByName": "", "replyCount": float64(0)} {
		if got, ok := obj[key]; !ok || got != want {
			t.Errorf("字段 %s 的空值不正确", key)
		}
	}
	if strings.Contains(string(buf), "private") {
		t.Fatal("不得返回内部查询字段")
	}
}
