package assist

import (
	"strings"
	"testing"
	"time"

	"yechuan/internal/core"
)

func pointer(value int) *int { return &value }

func setup(t *testing.T, in input, body string) *work {
	t.Helper()
	in.Version = 1
	w := &work{in: in, doc: document{Body: body, Title: "旧标题", Version: 1}}
	if err := in.validate(); err != nil {
		t.Fatal(err)
	}
	if err := w.selectText(); err != nil {
		t.Fatal(err)
	}
	if err := w.prompt(nil); err != nil {
		t.Fatal(err)
	}
	return w
}

func TestSelection(t *testing.T) {
	const body = "🌍前言\r\n## 章节\n写在这里"
	if units("🌍") != 2 {
		t.Fatal("长度错误")
	}
	for _, r := range []span{{0, 1}, {0, 5}, {-1, 2}, {0, 80}, {3, 2}, {1, 1}} {
		if _, _, err := region(body, &r); err == nil {
			t.Fatalf("偏移应无效 %v", r)
		}
	}
	w := setup(t, input{Action: "continue", Cursor: pointer(units(body))}, body)
	if strings.Contains(w.preview.Prompt, "前言") || !strings.Contains(w.preview.Prompt, "章节") {
		t.Fatal(w.preview.Prompt)
	}
	w = setup(t, input{Action: "rewrite", Scope: "selection", Range: &span{3, 5}}, "甲乙甲甲乙")
	p, err := w.proposal("新")
	if err != nil {
		t.Fatal(err)
	}
	d, err := w.merge(adoption{Candidate: p.Candidate, Mode: "replace"})
	if err != nil || d.Body != "甲乙甲新" {
		t.Fatal(d, err)
	}
	if _, _, err = continuation("代码 `pwd`", 5); err == nil {
		t.Fatal("应拒绝代码内光标")
	}
	bodyLong := strings.Repeat("🌍", 2000)
	start, end, err := continuation(bodyLong, 4000)
	if err != nil || end-start != 6000 {
		t.Fatal(start, end, err)
	}
}

func TestLayoutAndRewrite(t *testing.T) {
	const raw = "部署流程\n备份\n恢复\n\n```sh\n内部命令\n```\n\n[指南](https://internal.example/secret)"
	w := setup(t, input{Action: "format", Scope: "document"}, raw)
	if strings.Contains(w.preview.Prompt, "internal.example") || strings.Contains(w.preview.Prompt, "内部命令") {
		t.Fatal("泄露受保护素材")
	}
	p, err := w.proposal(`{"edits":[{"id":1,"style":"h2"},{"id":2,"style":"ordered"},{"id":3,"style":"ordered"}]}`)
	if err != nil || p.Candidate.Body != strings.Replace(raw, "部署流程\n备份\n恢复", "## 部署流程\n\n1. 备份\n2. 恢复", 1) {
		t.Fatal(p, err)
	}
	for _, v := range []string{"改写正文", `{"edits":[{"id":1,"style":"h2","body":"篡改"}]}`, `{"edits":[{"id":50,"style":"bullet"}]}`} {
		if _, err = w.proposal(v); err == nil {
			t.Fatal(v)
		}
	}
	w = setup(t, input{Action: "rewrite", Scope: "document"}, "请查阅 [操作指南](https://private.example)")
	if _, err = w.proposal("改写时丢失了引用"); err == nil {
		t.Fatal("允许丢失引用")
	}
	p, err = w.proposal("参见 ⟦YC1⟧")
	if err != nil || p.Candidate.Body != "参见 [操作指南](https://private.example)" {
		t.Fatal(p, err)
	}
	w = setup(t, input{Action: "rewrite", Scope: "document"}, "第一段较长\n\n第二段较长")
	p, err = w.proposal("第一段\n\n第二段")
	if err != nil || len(p.Changes) != 2 {
		t.Fatal(p, err)
	}
	d, err := w.merge(adoption{Candidate: p.Candidate, Mode: "replace", Selected: []int{1}})
	if err != nil || d.Body != "第一段较长\n\n第二段" {
		t.Fatal(d, err)
	}
	if _, err = selectedText(w.doc.Body, p.Candidate.Body, []int{1, 1}); err == nil {
		t.Fatal("重复选择应失败")
	}
	if len(changes("第一段\n\n第二段", "第二段\n\n第一段")) > 0 {
		t.Fatal("乱序不能单独采纳")
	}
}

func TestExplicitInputs(t *testing.T) {
	for _, in := range []input{
		{Action: "continue"}, {Action: "format", Notes: "不允许"}, {Action: "rewrite", Style: "custom"}, {Action: "titles", Style: "correct"},
		{Action: "unknown"}, {Action: "generate", Topic: "写", Template: "unknown"}, {Action: "generate"}, {Action: "summary", Previous: "草稿"},
		{Action: "normalize", Instruction: "其他"}, {Action: "generate", Topic: "写", Notes: strings.Repeat("哈", 8001)},
	} {
		in.Version = 1
		if in.validate() == nil {
			t.Fatal(in.Action)
		}
	}
	// 普通写作仍拒绝上传凭据。排版在 TestLayoutRedaction 中验证先脱敏、再发送。
	for _, action := range []string{"rewrite", "summary", "titles"} {
		for _, s := range []string{"api_key=sk-private-000000000000000", `{"password":"plain123"}`, "Authorization: Bearer xyzabc"} {
			w := &work{in: input{Action: action, Scope: "document"}, doc: document{Body: s}, end: len(s)}
			if code, _ := core.PublicProblem(w.prompt(nil)); code != "ai_sensitive" {
				t.Fatal(action, s, code)
			}
		}
	}
	w := setup(t, input{Action: "generate", Topic: "开会", Template: "meeting"}, "不应自动读取")
	if strings.Contains(w.preview.Prompt, "不应自动读取") {
		t.Fatal("隐式扩大了发送范围")
	}
	for _, v := range []string{`{"title":"标题","body":"正文"}`, `{"title":"标题","body":"<script>","summary":"导语"}`, `{"title":"标题","body":"![x](x)","summary":"导语"}`} {
		if _, err := w.proposal(v); err == nil {
			t.Fatal("允许无效结果")
		}
	}
	p, err := w.proposal(`{"title":"会议","summary":"导语","body":"会议纪要"}`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.merge(adoption{Candidate: p.Candidate, Mode: "replaceAll"}); err == nil {
		t.Fatal("未二次确认覆盖")
	}
}

func TestConfirmation(t *testing.T) {
	w := &work{binding: "当前空间和会话"}
	c := candidate{Body: "候选"}
	token, exp := w.issue("apply", c)
	if exp <= time.Now().Unix() || w.verify("apply", token, c) != nil {
		t.Fatal("应在有效期内可用")
	}
	if w.verify("generate", token, c) == nil || w.verify("apply", token, candidate{Body: "篡改"}) == nil || w.verify("apply", "1."+sign("apply", w.binding, 1, c), c) == nil {
		t.Fatal("无效的采纳凭证")
	}
	w.binding = "另一个账号"
	if w.verify("apply", token, c) == nil {
		t.Fatal("不得复用其他用户的预览")
	}
}
