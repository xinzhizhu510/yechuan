package transfer

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"
)

func testArchive(t *testing.T, pairs ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for i := 0; i < len(pairs); i += 2 {
		h := &zip.FileHeader{Name: pairs[i], Method: zip.Store}
		if pairs[i] == "symlink" {
			h.SetMode(fs.ModeSymlink | 0644)
		}
		if pairs[i] == "encrypted" {
			h.Flags = 1
		}
		f, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write([]byte(pairs[i+1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func previewArchive(t *testing.T, pairs ...string) *archive {
	t.Helper()
	a, err := parseArchive(t.Context(), "测试.zip", testArchive(t, pairs...))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestArchiveMrDoc(t *testing.T) {
	// 按 PyYAML 默认导出的字段顺序，children 和 toc 列表本身不增加缩进。
	const manifest = `project_desc: "编写\n示例"
project_name: 团队手册
project_role: 2
toc:
- children:
  - children: []
    editor_mode: 3
    file: 背景-20.md
    id: 20
    name: 背景
    parent_doc: 10
  editor_mode: 1
  file: ./概览-10.md
  id: 10
  name: 概览
  parent_doc: 0
- children: []
  editor_mode: 2
  file: 参数-30.md
  id: 30
  name: 参数
  parent_doc: 0
`
	a := previewArchive(t,
		"手册/参数-30.md", "",
		"手册/背景-20.md", "<b>示例</b>",
		"手册/media/demo.jpg", "image",
		"手册/概览-10.md", "\ufeff![图](./media/demo.jpg)\r\n",
		"手册/mrdoc.yaml", "\ufeff"+manifest,
		"__MACOSX/._参数-30.md", "索引",
	)
	if a.Name != "团队手册" || a.Description != "编写\n示例" || a.Format != "mrdoc" || string(a.Files["media/demo.jpg"]) != "image" {
		t.Fatalf("文集或资源不匹配 %#v", a)
	}
	want := []entry{
		{Kind: "doc", Title: "概览", Path: "概览-10.md", SourceID: "10", Parent: -1, Body: "![图](./media/demo.jpg)\r\n"},
		{Kind: "doc", Title: "背景", Path: "背景-20.md", SourceID: "20", Parent: 0, Body: "<b>示例</b>"},
		{Kind: "doc", Title: "参数", Path: "参数-30.md", SourceID: "30", Parent: -1},
	}
	if !slices.Equal(a.Entries, want) || len(a.Issues) != 1 || a.Issues[0].Code != "rich_text" {
		t.Fatalf("层级、原文或告警不匹配 %#v %#v", a.Entries, a.Issues)
	}
}

func TestArchiveLegacyMrDoc(t *testing.T) {
	a := previewArchive(t, "mrdoc.yml", `project_name: 旧手册
toc:
- name: 父
  file: 父.md
  children:
  - name: 章节
    file: 章节.md
  - name: 章节
    file: 章节-95.md
  - name: 缺失
    file: missing.md
    children:
    - name: 孙
      file: 孙.md
- name: 数据
  file: 错误.md
- name: 重复文件
  file: ./父.md
`,
		"父.md", "父文档", "章节.md", "第一篇", "章节-95.md", "第二篇",
		"孙.md", "第三层", "错误.md", "\xff", "孤儿-42.md", "其它", "media/附件.md", "附件")
	if len(a.Entries) != 6 || a.Entries[2].Title != "章节（2）" || a.Entries[2].SourceID != "95" ||
		a.Entries[3].Kind != "folder" || a.Entries[4].Parent != 3 || a.Entries[5].SourceID != "42" {
		t.Fatalf("旧版还原错误 %#v", a.Entries)
	}
	var got []string
	for _, v := range a.Issues {
		got = append(got, v.Code)
	}
	if !slices.Equal(got, []string{"duplicate_title", "missing_document", "unsupported_document", "duplicate_reference", "unlisted_document"}) {
		t.Fatalf("告警不完整 %v", got)
	}
}

func TestArchiveFlatMrDoc(t *testing.T) {
	const manifest = `toc:
- {name: 子文档, file: 子-22.md, id: 22, parent_doc: 17}
- {name: 父文档, file: 父-17.md, parent_doc: 0}
- {name: 无上级, file: 丢-99.md, parent_doc: 93}
`
	a := previewArchive(t, "mrdoc.yaml", manifest, "丢-99.md", "C", "子-22.md", "B", "父-17.md", "A")
	if len(a.Entries) != 3 || a.Entries[0].Title != "父文档" || a.Entries[1].Parent != 0 || a.Entries[2].Parent != -1 || len(a.Issues) != 1 || a.Issues[0].Code != "missing_parent" {
		t.Fatalf("扁平清单还原失败 %#v %#v", a.Entries, a.Issues)
	}
}

func TestArchiveMarkdown(t *testing.T) {
	a := previewArchive(t, "答疑.markdown", "B", "文档/说明.MD", "A", "文档/图片.png", "img")
	if a.Format != "markdown" || a.Name != "测试" || len(a.Entries) != 3 || a.Entries[0].Kind != "folder" || a.Entries[1].Parent != 0 || a.Entries[2].Body != "B" {
		t.Fatalf("普通目录还原错误 %#v", a)
	}
	single, err := parseArchive(t.Context(), "随笔.md", []byte("\ufeff\r\n# 随笔🌱"))
	if err != nil || len(single.Entries) != 1 || single.Name != "随笔" || single.Entries[0].Body != "\r\n# 随笔🌱" {
		t.Fatalf("单篇 Markdown 失败 %#v %v", single, err)
	}
}

func TestArchiveYechuan(t *testing.T) {
	manifest := yechuanManifest{Format: "yechuan", Version: 1, Name: "项目手册", Description: "原文", Items: []yechuanItem{
		{Kind: "folder", Title: "目录", Parent: -1},
		{Kind: "doc", Title: "父文档", Path: "docs/1.md", Parent: 0},
		{Kind: "doc", Title: "子文档", Path: "docs/2.md", Parent: 1},
	}}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	const raw = "\ufeff一\x00\r\n"
	a := previewArchive(t, "yechuan.json", string(data), "docs/2.md", "二", "media/附件.md", "附件", "docs/1.md", raw)
	if a.Format != "yechuan" || a.Description != "原文" || len(a.Entries) != 3 || a.Entries[2].Parent != 1 || a.Entries[1].Body != raw {
		t.Fatalf("页川包还原错误 %#v", a)
	}
}

func TestArchiveRejectsUnsafeInput(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := parseArchive(ctx, "1.md", []byte("a")); !errors.Is(err, context.Canceled) {
		t.Fatalf("未响应请求取消 %v", err)
	}
	invalid := [][]string{
		{"../越界.md", "x"},
		{"a/../越界.md", "x"},
		{"/绝对.md", "x"},
		{"c:/绝对.md", "x"},
		{"..\\越界.md", "x"},
		{"symlink", "x"},
		{"encrypted", "x"},
		{"./重复.md", "x", "重复.md", "y"},
		{strings.Repeat("子目录/", maxArchiveDepth+1) + "越界.md", "x"},
		{"mrdoc.yaml", "toc: ["},
		{"mrdoc.yaml", "toc: &x [*x]"},
		{"mrdoc.yaml", "toc:\n- {id: 12, parent_doc: 12, file: 首页.md}"},
		{"mrdoc.yaml", "toc: " + strings.Repeat("[", 500) + strings.Repeat("]", 500)},
		{"mrdoc.yaml", "toc:\n- file: ../越界.md"},
		{"mrdoc.yaml", "toc: []", "mrdoc.yml", "toc: []"},
		{"yechuan.json", `{"format":"yechuan","version":1,"items":[{"kind":"doc","path":"首页.md","parent":0}]}`},
		{"超长.md", strings.Repeat("x", (1<<20)+1)},
	}
	for i, files := range invalid {
		data := testArchive(t, append(files, "首页.md", "合法正文")...)
		if _, err := parseArchive(t.Context(), "输入.zip", data); err == nil {
			t.Errorf("第 %d 个不安全包被接受", i)
		}
	}
	data := testArchive(t, "文档.md", "唯一正文")
	at := bytes.Index(data, []byte("唯一正文"))
	data[at] ^= 1
	if _, err := parseArchive(t.Context(), "损坏.zip", data); err == nil {
		t.Fatal("未检查 ZIP 校验和")
	}
}

func TestArchiveLimitsAndSourceIDs(t *testing.T) {
	var manifest strings.Builder
	manifest.WriteString("project_name: 团队\ntoc:\n")
	pairs := []string{}
	for i := 0; i < maxArchiveNodes; i++ {
		name := fmt.Sprintf("文档%d", i)
		fmt.Fprintf(&manifest, "- children: []\n  editor_mode: 1\n  file: %s.md\n  id: %d\n  name: %s\n  parent_doc: 0\n", name, 9007199254740993+i, name)
		pairs = append(pairs, name+".md", name)
	}
	pairs = append(pairs, "mrdoc.yaml", manifest.String())
	a := previewArchive(t, pairs...)
	if len(a.Entries) != maxArchiveNodes || len(a.Issues) != 0 || a.Entries[0].SourceID != "9007199254740993" {
		t.Fatalf("超出 JS 安全整数的编号或数量上限处理错误")
	}
	extra := testArchive(t, append(pairs, "多余文档.md", "文档")...)
	if _, err := parseArchive(t.Context(), "输入.zip", extra); err == nil {
		t.Fatal("未限制文档及目录总数")
	}
	a = previewArchive(t, "mrdoc.yaml", "toc:\n- {file: 一-9.md}\n- {file: 二-9.md}", "一-9.md", "a", "二-9.md", "b")
	if len(a.Entries) != 2 || a.Entries[0].SourceID != "" || a.Entries[1].SourceID != "" || len(a.Issues) != 1 || a.Issues[0].Code != "duplicate_id" {
		t.Fatal("存在歧义的原站编号不能直接用于内链转换")
	}
}
