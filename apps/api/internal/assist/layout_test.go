package assist

import (
	"encoding/json"
	"strings"
	"testing"

	"yechuan/internal/core"
)

func TestLayoutRedaction(t *testing.T) {
	const marker = "example-not-for-model"
	for _, tc := range []struct{ content, expect string }{
		{"api_key=sk-private-000000000000000", "api_key=*****"},
		{`{"password":"plain123"}`, `{"password":"*****"}`},
		{"Authorization: Bearer xyzabc", "Authorization: Bearer *****"},
		{"密钥：" + marker + "。先保存。", "密钥：*****。先保存。"},
		{"密钥：\n" + marker, "密钥：\n`*****`"},
		{"-----BEGIN PRIVATE KEY-----\n" + marker + "\n-----END PRIVATE KEY-----", "-----BEGIN PRIVATE KEY-----\n`*****`\n-----END PRIVATE KEY-----"},
		{"`Authorization: Bearer " + marker + "`", "`Authorization: Bearer *****`"},
		{"clientSecret: " + marker, "clientSecret: *****"},
		{"密钥：`" + marker + "`", "密钥：`*****`"},
		{"这是一个 token=" + marker, "这是一个 token=*****"},
		{"```env\nDEEPSEEK_API_KEY=" + marker + "\n```", "```env\nDEEPSEEK_API_KEY=*****\n```"},
		{"| 键 | 值 |\n|---|---|\n| API_KEY | " + marker + " |", "| 键 | 值 |\n|---|---|\n| API_KEY | ***** |"},
		{"[下载](https://files.example.net/file?token=" + marker + "&lang=zh)", "[下载](https://files.example.net/file?token=*****&lang=zh)"},
	} {
		for _, action := range []string{"format", "normalize"} {
			t.Run(action+"/"+tc.expect, func(t *testing.T) {
				in := input{Action: action, Scope: "document"}
				if action == "format" {
					in.Instruction = "排版时留意 API_KEY=" + marker
				}
				body := "部署说明\n\n" + tc.content + "\n\n结尾"
				w := setup(t, in, body)
				if w.preview.RedactionCount != 1 {
					t.Fatal("正文凭据数", w.preview.RedactionCount)
				}
				if action == "format" {
					if w.preview.InstructionRedactionCount != 1 || w.preview.Local {
						t.Fatal("要求中的凭据未正确识别")
					}
					var content struct {
						Source      []json.RawMessage `json:"source"`
						Instruction string            `json:"instruction"`
					}
					if err := json.Unmarshal([]byte(w.preview.Prompt), &content); err != nil || len(content.Source) < 2 || !strings.Contains(content.Instruction, "*****") {
						t.Fatal("模型未收到预期结构", err)
					}
				} else if !w.preview.Local || w.preview.Prompt != "" || w.preview.System != "" {
					t.Fatal("本地整理不应调用外部模型")
				}
				p, err := w.proposal(`{"edits":[]}`)
				if err != nil {
					t.Fatal(err)
				}
				if p.RedactionCount != 1 || !strings.Contains(p.Candidate.Body, tc.expect) {
					t.Fatal("候选未按预期脱敏")
				}
				d, err := w.merge(adoption{Candidate: p.Candidate, Mode: "replace"})
				if err != nil || d.Body != p.Candidate.Body || w.doc.Body != body {
					t.Fatal("无法预览本地脱敏后的正文", err)
				}
				data, err := json.Marshal([]any{w.preview, p, d})
				if err != nil {
					t.Fatal(err)
				}
				for _, secret := range []string{marker, "private-000000", "plain123", "xyzabc"} {
					if strings.Contains(string(data), secret) {
						t.Fatal("预览或合并结果泄露凭据")
					}
				}
			})
		}
	}
}

func TestLayoutProtectedOnly(t *testing.T) {
	const source = "```sh\nAPI_KEY=do-not-send-012345\necho $HOME\n```"
	for _, action := range []string{"format", "normalize"} {
		w := setup(t, input{Action: action, Scope: "document"}, source)
		if !w.preview.Local || w.preview.RedactionCount != 1 || w.preview.Prompt != "" {
			t.Fatal("只有代码时应走本地脱敏")
		}
		p, err := w.proposal("")
		if err != nil || p.Candidate.Body != strings.Replace(source, "do-not-send-012345", "*****", 1) {
			t.Fatal("保护块还原异常", err)
		}
		if err = w.verify("apply", p.Ticket, candidate{Body: source}); err == nil {
			t.Fatal("不允许替换签名候选")
		}
		if _, err = w.merge(adoption{Mode: "replace", Candidate: candidate{Body: source + "\n[新增](https://invalid.example)"}}); err == nil {
			t.Fatal("允许创建新链接")
		}
	}
}

func TestLockedListIsLocal(t *testing.T) {
	w := setup(t, input{Action: "format", Scope: "document"}, "- 账号配置\n- API_KEY=secret-for-list")
	if !w.preview.Local || w.preview.Prompt != "" || w.preview.RedactionCount != 1 {
		t.Fatal("只有已排版列表时不应发送空计划")
	}
	p, err := w.proposal("")
	if err != nil || p.Candidate.Body != "- 账号配置\n- API_KEY=*****" {
		t.Fatal("应保留列表结构并脱敏", err)
	}
}

func TestStandaloneSecretIsLocal(t *testing.T) {
	w := setup(t, input{Action: "format", Scope: "document"}, "sk-example-secret-abcdef")
	if !w.preview.Local || w.preview.Prompt != "" || w.preview.RedactionCount != 1 {
		t.Fatal("单独的密钥无需调用模型")
	}
	p, err := w.proposal("")
	if err != nil || p.Candidate.Body != "`*****`" {
		t.Fatal("独立的掩码应按字面量显示", err)
	}
}

func TestLayoutOutboundCheck(t *testing.T) {
	for _, text := range []string{"password=*****\napiKey=unhandled-secret", "Bearer unprocessed123", "API_KEY=\n\ncredential", "https://", "/api/shares/"} {
		// 模拟格式匹配器漏掉的明文，出站前必须再次检查。
		if _, err := checkedLayoutText(text, "原文"); err == nil {
			t.Fatal("出站检查未能阻止疑似明文")
		}
	}
}

func TestIncompleteKey(t *testing.T) {
	const broken = "-----BEGIN PRIVATE KEY-----\nexample-secret\n\n## 其他章节\n请保留这一段。"
	for _, tc := range []struct{ action, body, instruction string }{
		{"normalize", broken, ""},
		{"format", broken, ""},
		{"format", "完整正文", broken},
	} {
		w := &work{in: input{Action: tc.action, Scope: "document", Instruction: tc.instruction}, doc: document{Body: tc.body}, end: len(tc.body)}
		if err := w.prompt(nil); err == nil || w.preview.Prompt != "" || w.doc.Body != tc.body {
			t.Fatal("不应外发或替换范围不明的私钥")
		}
	}
}

func TestLayoutSelectionBoundary(t *testing.T) {
	const a = "🌱保留原样\nAPI_KEY=keep-outside-selection\n\n"
	const selected = "令牌：demo-credential-002\n\n```sh\nsecret=demo-code-0001\n```"
	const b = "\n\n不改这里"
	in := input{Action: "format", Scope: "selection", Range: &span{units(a), units(a + selected)}}
	w := setup(t, in, a+selected+b)
	p, err := w.proposal(`{"edits":[]}`)
	if err != nil {
		t.Fatal(err)
	}
	if w.preview.RedactionCount != 2 || strings.Contains(w.preview.Prompt, "outside-selection") || strings.Contains(w.preview.Prompt, "demo-") {
		t.Fatal("选区外内容或敏感值被带入")
	}
	d, err := w.merge(adoption{Mode: "replace", Candidate: p.Candidate})
	if err != nil || d.Body != a+"令牌：*****\n\n```sh\nsecret=*****\n```"+b {
		t.Fatal("选区位置发生偏移", err)
	}
	for _, pair := range [][2]string{
		{"```sh\npassword=do-not-send\n```", "password=do-not-send"},
		{"-----BEGIN PRIVATE KEY-----\ninternal-content\n-----END PRIVATE KEY-----", "internal-content"},
		{"头\n[链接](https://example.net/)\n尾", "[链接](https://example.net/)"},
	} {
		start := strings.Index(pair[0], pair[1])
		w := &work{doc: document{Body: pair[0]}, in: input{Version: 1, Action: "format", Scope: "selection", Range: &span{units(pair[0][:start]), units(pair[0][:start]) + units(pair[1])}}}
		err := w.selectText()
		if err == nil {
			err = w.prompt(nil)
		}
		if code, _ := core.PublicProblem(err); code != "invalid_ai_input" && code != "ai_range" {
			t.Fatal("不应允许截断或仅有无凭据的保护块", code)
		}
	}
}

func TestLayoutRedactionIsIdempotent(t *testing.T) {
	w := setup(t, input{Action: "normalize", Scope: "document"}, "API_KEY=*****")
	if w.preview.RedactionCount != 0 {
		t.Fatal("掩码不应重复计数")
	}
	p, err := w.proposal("")
	if err != nil {
		t.Fatal(err)
	}
	_, err = w.merge(adoption{Mode: "replace", Candidate: p.Candidate})
	if code, _ := core.PublicProblem(err); code != "ai_unchanged" {
		t.Fatal("无改动时不得保存", code)
	}
}
