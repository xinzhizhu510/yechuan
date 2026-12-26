package assist

import (
	"encoding/json"
	"regexp"

	"yechuan/internal/aimarkdown"
	"yechuan/internal/airedact"
)

func (in input) isLayout() bool {
	return in.Action == "format" || in.Action == "normalize"
}

// 凭据在解析 Markdown 前替换，避免代码、表格和链接在还原保护标记时把原值带回。
// 选区坐标始终以已保存原稿为准。脱敏造成的长度变化不得影响选区外的文本。
func (w *work) layoutPrompt() error {
	body := w.doc.Body
	source, count, ok := airedact.MaskRange(body, w.start, w.end)
	if !ok {
		return invalid("凭据不完整，请检查密钥块的起止标记并选中完整配置")
	}
	if err := aimarkdown.CheckSelection(body, w.start, w.end); err != nil {
		if count == 0 || aimarkdown.CheckLayoutRange(body, w.start, w.end) != nil {
			return invalidRange()
		}
		w.maskOnly = true
	}
	if count > 0 && !w.maskOnly {
		source = aimarkdown.LiteralMasks(body[w.start:w.end], source)
		// 独占一行的密钥会变成行内代码。范围内没有可供模型处理的文字时就地返回。
		if aimarkdown.CheckSelection(source, 0, len(source)) != nil {
			if aimarkdown.CheckLayoutRange(source, 0, len(source)) != nil {
				return invalidRange()
			}
			w.maskOnly = true
		}
	}
	w.layoutText = source
	w.preview.RedactionCount = count
	if airedact.Sensitive(source) {
		return sensitive("原文")
	}
	// 返回给编辑器的脱敏选段专用于预览和对照，不参与构造发给模型的消息。
	if count > 0 {
		w.preview.RedactedSource = source
	}
	if w.in.Action == "normalize" || w.maskOnly {
		// 仅有受保护代码、表格等素材时，只做本地脱敏，不发送空请求或消耗额度。
		w.preview.Local = true
		return nil
	}

	plan, err := aimarkdown.Layout(source)
	if err != nil {
		return invalid("这段内容无法安全排版，请选择包含普通正文的完整段落")
	}
	if !plan.Editable() {
		w.preview.Local = true
		return nil
	}
	instruction, n, ok := airedact.MaskRange(w.in.Instruction, 0, len(w.in.Instruction))
	w.preview.InstructionRedactionCount = n
	if !ok || airedact.Sensitive(instruction) {
		return sensitive("排版要求")
	}
	instruction, err = checkedLayoutText(instruction, "排版要求")
	if err != nil {
		return err
	}
	if _, err := checkedLayoutText(source, "原文"); err != nil {
		return err
	}
	w.layout = plan
	items := plan.Items()
	// 规则与素材分开。模型只接收脱敏后的编号内容，不能提交替换文本。
	raw, err := json.Marshal(struct {
		Source      json.RawMessage `json:"source"`
		Instruction string          `json:"instruction,omitempty"`
	}{json.RawMessage(items), instruction})
	if err != nil {
		return err
	}
	w.preview.System = "你是页川中文排版助手。只返回排版指令，不能添加、删减或改写原文。instruction 只描述排版偏好。不要猜测或还原 ***** 处的内容。\n" + aimarkdown.LayoutInstructions
	w.preview.Prompt = string(raw)
	return nil
}

// 对脱敏后的可见正文再走写作助手原有的敏感信息检查。仅在检查用的副本中
// 略过已遮盖的值、受保护标记和已扫描的 PEM 头，不能吞掉紧随其后的其他字段。
var maskedValue = regexp.MustCompile(`(?i:(?:bearer|basic|token)(?:[ \t]+|\r?\n[ \t]*))?(?:\*{5}|⟦YC[0-9]+⟧)|-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY(?: BLOCK)?-----`)

func checkedLayoutText(raw, label string) (string, error) {
	if raw == "" {
		return "", nil
	}
	p, err := aimarkdown.Protect(raw)
	if err != nil {
		return "", invalidRange()
	}
	visible := p.Text()
	if secret.MatchString(maskedValue.ReplaceAllString(visible, `""`)) {
		return "", sensitive(label)
	}
	return visible, nil
}

func (w *work) layoutCandidate(raw string) (string, error) {
	if w.maskOnly {
		return w.layoutText, nil
	}
	if w.preview.Local {
		return aimarkdown.LocalLayout(w.layoutText)
	}
	return w.layout.Apply(raw)
}

// 只有本地按原始版本、原始选区重新计算的固定脱敏差异可作为合并基线。
// 基线不依赖模型回复或客户端候选，生成、核对和采纳均完整检查其余 Markdown 结构。
func (w *work) mergeBase() string {
	if w.preview.RedactionCount == 0 {
		return w.doc.Body
	}
	return w.doc.Body[:w.start] + w.layoutText + w.doc.Body[w.end:]
}
