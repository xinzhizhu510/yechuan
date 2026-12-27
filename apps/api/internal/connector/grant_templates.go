package connector

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"
	"yechuan/internal/core"
)

var builtinGrantTemplates = []Template{
	{"issue", "技术问题记录", "按证据整理排查过程，未核实的结论标为待验证。", "## 问题背景\n\n## 问题现象\n\n## 排查过程\n\n## 原因分析\n\n## 解决方案\n\n## 验证结果\n\n## 经验总结"},
	{"deploy", "部署记录", "记录发布、验证及回滚条件。", "## 部署范围\n\n## 准备工作\n\n## 操作步骤\n\n## 验证结果\n\n## 回滚条件与步骤"},
	{"daily", "开发日志", "梳理已完成事项与待办。", "## 本次目标\n\n## 完成内容\n\n## 验证情况\n\n## 下一步"},
	{"manual", "操作手册", "描述适用场景及可复现步骤。", "## 适用场景\n\n## 前置条件\n\n## 操作步骤\n\n## 预期结果\n\n## 常见问题"},
}

func templatePresent(list []Template, id string) bool {
	return slices.ContainsFunc(list, func(t Template) bool { return t.ID == id })
}
func changeGrantTemplate(ctx context.Context, tx *gorm.DB, uid string, in grantInput) error {
	list, err := Templates(ctx, tx, uid)
	if err != nil {
		return err
	}
	t := in.Template
	if t.ID != "" && (!core.ValidID(t.ID) || !templatePresent(list, t.ID)) {
		return grantDenied()
	}
	if in.Action == "deleteTemplate" {
		if t.ID == "" {
			return grantDenied()
		}
		grants, err := personalGrants(ctx, tx, uid)
		if err != nil {
			return err
		}
		for _, c := range grants {
			if c.TemplateID == t.ID || slices.ContainsFunc(c.Rules, func(r Rule) bool { return r.TemplateID == t.ID }) {
				return core.Error(409, "template_in_use", "模板仍被连接或项目引用，请先更换模板")
			}
		}
	} else {
		t.Name, t.Description, t.Body = strings.TrimSpace(t.Name), strings.TrimSpace(t.Description), strings.TrimSpace(t.Body)
		if !grantLabel(t.Name) || utf8.RuneCountInString(t.Description) > 500 || t.Body == "" || utf8.RuneCountInString(t.Body) > 16384 {
			return grantInvalid("请检查模板名称、说明和正文长度")
		}
		if t.ID == "" && len(list)-len(builtinGrantTemplates) >= 100 {
			return grantInvalid("自定义模板已达上限")
		}
		if slices.ContainsFunc(list, func(v Template) bool { return !strings.EqualFold(t.ID, v.ID) && strings.EqualFold(t.Name, v.Name) }) {
			return grantInvalid("模板名称已存在")
		}
		text := t.Name + "\n" + t.Description + "\n" + t.Body
		if _, count, err := sanitizeText(text); err != nil || count > 0 {
			return grantInvalid("模板中包含敏感信息，请先移除")
		}
	}
	return writeGrantTemplate(ctx, tx, uid, in.Action, t)
}
