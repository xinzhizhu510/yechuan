import { test } from "node:test";
import assert from "node:assert/strict";
import { render, extractTitle } from "../apps/web/src/workspace.ts";
import { reference } from "../apps/web/src/editor/reference.ts";
import {
  draftKey,
  keep,
  lookup,
  clearDrafts,
} from "../apps/web/src/editor/drafts.ts";

test("仅提取正文中的第一个一级标题，保留代码、引用和原始空行", () => {
  const before = "~~~md\n# 代码示例\n~~~\n\n> # 引用\n\n";
  const after = "正文\n\n# 另一个标题\n";
  assert.deepEqual(extractTitle(before + "# **页川** 文档\n\n" + after), {
    title: "页川 文档",
    body: before + after,
  });
  assert.deepEqual(extractTitle("指南\n===\n\n正文"), {
    title: "指南",
    body: "正文",
  });
  assert.equal(extractTitle(before + "## 标题"), undefined);
  assert.equal(extractTitle("# " + "字".repeat(256)), undefined);
});
test("即时渲染块、源码行号和阅读预览一致，表格、任务和高亮可用", () => {
  const result = render(
    "## 章节\n\n- [x] 完成\n- [ ] 继续\n\n==重点==\n\n| 列 |\n|---|\n| 值 |\n\n~~~go\nfunc main(){}\n~~~",
  );
  assert.equal(result.headings[0].line, 1);
  assert.deepEqual(
    result.blocks.map((b) => b.start),
    [1, 3, 6, 8, 12],
  );
  assert.equal(result.blocks.map((b) => b.html).join(""), result.html);
  assert.match(result.html, /☑ 完成/);
  assert.match(result.html, /☐ 继续/);
  assert.match(result.html, /<mark>重点<\/mark>/);
  assert.match(result.html, /<table>/);
  assert.equal(result.blocks.at(-1)?.code, "func main(){}\n");
  assert.match(result.html, /hljs-keyword/);
});
test("拒绝外部图片与不安全链接，保留授权图片、文件名和内部文档链接", () => {
  const book = "a".repeat(32),
    doc = "b".repeat(32);
  const asset = "/api/books/" + book + "/assets/" + doc;
  const link = "#book/" + book + "/" + doc;
  const html = render(
    [
      reference("设计[1].png", asset, true),
      reference("参考", link),
      reference("A](https://example.org)", asset),
    ].join("\n\n"),
  ).html;
  assert.ok(html.includes('src="' + asset + '"'));
  assert.ok(html.includes('href="' + link + '"'));
  assert.ok(html.includes('href="' + asset + '"'));
  assert.doesNotMatch(html, /href="https:/);
  const unsafe = render(
    "![外部](https://example.org/trace) ![越界](/api/session) ![x](data:image/png;base64,YQ==) [x](javascript:alert(1)) <img src=x>",
  ).html;
  assert.doesNotMatch(unsafe, /<img|href="javascript:/);
});
test("待同步草稿按用户、文集、文档隔离，撤权清除并可降级到内存", () => {
  const data: Record<string, string> = {};
  Object.defineProperty(globalThis, "sessionStorage", {
    configurable: true,
    value: Object.assign(data, {
      getItem(k: string) {
        return data[k] ?? null;
      },
      setItem(k: string, v: string) {
        data[k] = v;
      },
      removeItem(k: string) {
        delete data[k];
      },
    }),
  });
  try {
    const value = { title: "标题", body: "未提交正文", version: 5 };
    const a = draftKey("u1", "b1", "1"),
      b = draftKey("u1", "b2", "1"),
      c = draftKey("u2", "b1", "1");
    for (const key of [a, b, c]) assert.ok(keep(key, value));
    clearDrafts("u1", "b1");
    assert.equal(lookup(a), undefined);
    assert.deepEqual(lookup(b), value);
    clearDrafts("u1");
    assert.equal(lookup(b), undefined);
    assert.deepEqual(lookup(c), value);
    assert.ok(keep(c));
    assert.equal(lookup(c), undefined);
    Object.defineProperty(globalThis, "sessionStorage", {
      configurable: true,
      get() {
        throw new Error("storage disabled");
      },
    });
    assert.equal(keep(a, value), false);
    assert.equal(lookup(a), undefined);
  } finally {
    Reflect.deleteProperty(globalThis, "sessionStorage");
  }
});
