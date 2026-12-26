import { test } from "node:test";
import assert from "node:assert/strict";
import MarkdownIt from "markdown-it";
import { format, type Format } from "../apps/web/src/editor/commands.ts";

function apply(
  text: string,
  kind: Format,
  from = 0,
  to = text.length,
  value?: string,
) {
  const edit = format(text, from, to, kind, value);
  assert.ok(0 <= edit.from && edit.from <= edit.to && edit.to <= text.length);
  const body = text.slice(0, edit.from) + edit.insert + text.slice(edit.to);
  const { anchor, head } = edit;
  assert.ok(0 <= anchor && anchor <= head && head <= body.length);
  return { body, anchor, head, selected: body.slice(anchor, head) };
}

test("按 UTF-16 偏移格式化选区，重复命令取消，中文与 emoji 不丢失", () => {
  const text = "🌱 页川📚 团队";
  for (const kind of ["bold", "italic", "strike", "mark", "code"] as const) {
    const { body, anchor, head, selected } = apply(text, kind, 3, 7);
    assert.equal(selected, "页川📚");
    assert.notEqual(body, text);
    assert.equal(apply(body, kind, anchor, head).body, text);
    const empty = apply(text, kind, 3, 3);
    assert.ok(empty.selected.length);
  }
  assert.equal(apply(" 高亮 ", "mark").body, " ==高亮== ");
  assert.equal(apply("**页川**", "bold").body, "页川");
  assert.equal(apply("**页川**", "italic", 2, 4).body, "***页川***");
  assert.equal(apply("***页川***", "italic", 3, 5).body, "**页川**");
});

test("整行切换标题、正文、任务列表和引用，保留光标与未选中的下一行", () => {
  const heading = apply("第一个\n第二个\n第三个", "h3", 2, 8);
  assert.equal(heading.body, "### 第一个\n### 第二个\n第三个");
  assert.equal(heading.selected, "个\n### 第二个\n");
  assert.equal(
    apply(heading.body, "paragraph", heading.anchor, heading.head).body,
    "第一个\n第二个\n第三个",
  );
  const quoted = apply("  ## 中文", "quote", 6, 6);
  assert.equal(quoted.body, "  > 中文");
  assert.equal(quoted.anchor, 5);
  assert.equal(quoted.head, 5);
  assert.equal(
    apply("  - [x] 甲\n\n乙", "task").body,
    "  - [x] 甲\n\n- [ ] 乙",
  );
  assert.equal(apply("甲\n\n乙", "ordered").body, "1. 甲\n\n2. 乙");
  for (const key of [
    "bullet",
    "ordered",
    "task",
    "quote",
    "h1",
    "h2",
    "h3",
    "h4",
    "h5",
    "h6",
  ] as const) {
    const text = "甲\n乙\n";
    const { body, anchor, head } = apply(text, key);
    assert.equal(apply(body, key, anchor, head).body, text);
    const blank = apply("\n", key, 0, 0);
    assert.equal(blank.body[blank.head], "\n");
  }
});

test("链接和图片选中地址占位，有地址时选中说明，括号不能截断地址", () => {
  assert.equal(apply("文字", "link").selected, "https://");
  assert.equal(apply("", "image").body, "![图片说明](https://)");
  const image = apply("简介", "image", 0, 2, "/assets/图 (1).png");
  assert.equal(image.body, "![简介](/assets/图%20%281%29.png)");
  assert.equal(image.selected, "简介");
  assert.equal(apply("文档[一]", "link").body, "[文档\\[一\\]](https://)");
});

test("行内代码和代码块可包含反引号，表格与分隔线按独立块解析", () => {
  const md = new MarkdownIt();
  const fragment = apply("值`中文", "code");
  assert.match(md.render(fragment.body), /<code>值`中文<\/code>/);
  assert.equal(
    apply(fragment.body, "code", fragment.anchor, fragment.head).body,
    "值`中文",
  );
  const code = "```ts\nlet x = 1;\n```";
  const block = apply(code, "fence");
  assert.equal(block.selected, code);
  assert.equal(md.parse(block.body, {})[0].content, code + "\n");
  const table = apply("甲|乙", "table");
  assert.match(md.render(table.body), /<th>甲\|乙<\/th>/);
  assert.equal(table.selected, "甲\\|乙");
  assert.match(
    md.render(apply("甲乙", "rule", 0, 1).body),
    /<p>甲<\/p>\s*<hr>\s*<p>乙<\/p>/,
  );
});
