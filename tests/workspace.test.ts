import { test } from "node:test";
import assert from "node:assert/strict";
import { render } from "../apps/web/src/workspace.ts";

test("重复章节分配独立定位点，代码中的标题不进入大纲", () => {
  const result = render("## 概览\n\n### 概览\n\n~~~typescript\n#标题\n~~~");
  assert.deepEqual(
    result.headings.map((h) => h.level),
    [2, 3],
  );
  assert.notEqual(result.headings[0].id, result.headings[1].id);
  for (const h of result.headings)
    assert.ok(result.html.includes('id="' + h.id + '"'));
});
test("渲染禁用原始 HTML，按汉字与英文单词统计", () => {
  assert.doesNotMatch(render("<script>alert(1)</script>").html, /<script>/);
  assert.equal(render("页川 Markdown").words, 3);
});
test("对照预览中的同名章节有独立 DOM 标识，原文章节编号保持一致", () => {
  const left = render("## 概览", undefined, "left");
  const right = render("## 概览", undefined, "right");
  assert.deepEqual(left.headings, right.headings);
  assert.match(left.html, /id="left-heading-0"/);
  assert.match(right.html, /id="right-heading-0"/);
  assert.match(right.html, /data-heading="heading-0"/);
});
test("标题、引用和段落自然排版，只有表格和整块代码可横滚", () => {
  const normal = render(
    "# 长标题和标点，**页川**\n\n> 引文\n\n普通段落\n\n## 二级标题",
  );
  assert.equal(normal.firstTitle, "长标题和标点，页川");
  assert.equal(normal.headings[0].line, 1);
  assert.doesNotMatch(normal.html, /overflow-/);
  assert.doesNotMatch(normal.html, /data-md-scroll/);
  assert.equal(render("> # 引用内的标题").firstTitle, undefined);
  const wide = render(
    "> | 列 |\n> | --- |\n> | 内容 |\n\n~~~js\nlet x = 1\n~~~\n\n    缩进代码",
  );
  assert.match(wide.html, /<div [^>]*overflow-x-auto[^>]*>\s*<table>/);
  assert.equal(wide.html.match(/<pre [^>]*overflow-x-auto[^>]*>/g)?.length, 2);
  assert.equal(wide.html.match(/overflow-x-auto/g)?.length, 3);
  assert.equal(wide.html.match(/data-md-scroll="table"/g)?.length, 1);
  assert.equal(wide.html.match(/data-md-scroll="code"/g)?.length, 2);
  assert.match(
    render("> ~~~js\n> let x = 1\n> ~~~").html,
    /<blockquote>\s*<pre [^>]*data-md-scroll="code"/,
  );
  assert.doesNotMatch(wide.html, /<code [^>]*overflow-/);
});
