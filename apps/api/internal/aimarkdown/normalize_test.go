package aimarkdown

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPastedMarkdown(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"#部署手册\nAPI_KEY=*****\n安装步骤\n1、备份 `mysql`\n2、检查 [文件](path)\n##注意事项\n• 不要停服\n• 核对版本 1.2.3",
			"# 部署手册\n\nAPI_KEY=*****\n\n## 安装步骤\n\n1. 备份 `mysql`\n2. 检查 [文件](path)\n\n## 注意事项\n\n- 不要停服\n- 核对版本 1.2.3"},
		{"一、准备工作\n本文档用于初始化服务。\n二、操作流程\n（1）确认版本\n（2）运行安装\n\n\n\n后续说明",
			"## 一、准备工作\n\n本文档用于初始化服务。\n\n## 二、操作流程\n\n1. 确认版本\n2. 运行安装\n\n后续说明"},
		{"#迁移指南\r\n数据库版本为 8.4。\r\n3.导出\r\n4.导入\r\n完成。\r\n",
			"# 迁移指南\r\n\r\n数据库版本为 8.4。\r\n\r\n3. 导出\r\n4. 导入\r\n\r\n完成。\r\n"},
		{"#部署\nAPI_KEY=*****\nSECRET=*****\n##配置项\n-服务名\n-运行地址",
			"# 部署\n\nAPI_KEY=*****\nSECRET=*****\n\n## 配置项\n\n- 服务名\n- 运行地址"},
		{"##Guide\n**使用说明**\n1）运行\n2）检查", "## Guide\n\n**使用说明**\n\n1. 运行\n2. 检查"},
		{"#fff\n#123\n#tag\n#!/bin/bash\n-10.2\n-11.3\n1.20.4\n2.15.1\n2025.12.01\n2026.02.28",
			"#fff\n#123\n#tag\n#!/bin/bash\n-10.2\n-11.3\n1.20.4\n2.15.1\n2025.12.01\n2026.02.28"},
		{"1、第一项\n3、第三项", "1、第一项\n3、第三项"},
		{"1、前文\n2、后文\n5、第五项\n6、第六项", "1、前文\n2、后文\n5、第五项\n6、第六项"},
		{"-o\n-v\n-r", "-o\n-v\n-r"},
		{"1、*****\n2、*****", "1、*****\n2、*****"},
		{"  #版本更新\n  1、备份材料\n  2、运行脚本", "# 版本更新\n\n1. 备份材料\n2. 运行脚本"},
		{"**首行\n#内部\n1、这里\n2、依旧是强调**", "**首行\n#内部\n1、这里\n2、依旧是强调**"},
		{"#标题\n~~~md\n#内部\n1、这里\n2、代码\n~~~\n\n> ##示例\n> • 列表\n\n- 一级\n  - 二级",
			"# 标题\n\n~~~md\n#内部\n1、这里\n2、代码\n~~~\n\n> ##示例\n> • 列表\n\n- 一级\n  - 二级"},
	} {
		got, err := LocalLayout(tc.raw)
		if err != nil || got != tc.want {
			t.Errorf("%q: got %q %v want %q", tc.raw, got, err, tc.want)
		}
		if twice, err := LocalLayout(got); err != nil || twice != got {
			t.Errorf("second pass: %q => %q (%v)", got, twice, err)
		}
		p, err := Layout(tc.raw)
		if err != nil {
			t.Fatal(err)
		}
		if ai, err := p.Apply(`{"edits":[]}`); err != nil || ai != got {
			t.Errorf("empty plan: %q %v", ai, err)
		}
		if !json.Valid([]byte(p.Items())) || p.Prompt() != LayoutInstructions+p.Items() {
			t.Error("素材和系统指令应可分离")
		}
	}
}

func TestSplitLongProse(t *testing.T) {
	const preparation = "迁移前，先核对源文集的文章总数。随后把文集导出为压缩包，同时检查压缩包里的图片和附件是否齐全。"
	const execution = "接下来，在新空间选择导入并打开预览。遇到同名文档时先对照目录和内容，确认保留哪个版本后再继续。最后请所有者检查文档权限。"
	if got, err := LocalLayout(preparation + execution); err != nil || got != preparation+"\n\n"+execution {
		t.Fatal("应在自然转折前换段", got, err)
	}
	first := strings.Repeat("甲", 34) + "。" + strings.Repeat("乙", 36) + "！"
	second := strings.Repeat("丙", 25) + "？" + strings.Repeat("丁", 18) + "。"
	raw := first + second
	got, err := LocalLayout(raw)
	if err != nil || got != first+"\n\n"+second {
		t.Fatalf("长段分段失败 %q %v", got, err)
	}
	if twice, _ := LocalLayout(got); twice != got {
		t.Fatal("重复分段")
	}
	if mask, _ := LocalLayout(raw + " 密钥=*****"); mask != raw+" 密钥=*****" {
		t.Fatal("脱敏行禁止自动断句")
	}
	p, err := Layout(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := p.Apply(`{"edits":[{"id":1,"style":"quote"}]}`); err != nil || got != "> "+raw {
		t.Fatal("整行引用不应拆分", got, err)
	}
	if got, err := p.Apply(`{"edits":[{"id":3,"style":"break"}]}`); err != nil || got != first+"\n\n"+second {
		t.Fatal(got, err)
	}
}

func TestLayoutSuggestionOverrides(t *testing.T) {
	p, err := Layout("部署流程\n1、检查 `run`\n2、核对 [结果](local)\n提示：保持在线。")
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.Apply(`{"edits":[{"id":1,"style":"h3"},{"id":4,"style":"quote"}]}`)
	if err != nil || got != "### 部署流程\n\n1. 检查 `run`\n2. 核对 [结果](local)\n\n> 提示：保持在线。" {
		t.Fatal(got, err)
	}
}
