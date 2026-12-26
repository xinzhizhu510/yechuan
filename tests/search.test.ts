import { test } from "node:test";
import assert from "node:assert/strict";
import {
  changeFilter,
  parseSearch,
  rememberQuery,
  sameQuery,
  searchPath,
  segments,
} from "../apps/web/src/search/model.ts";

test("搜索条件只解析完整指令，保留短语、排除项、技术符号与链接", () => {
  const q =
    '"Vue  3" C++ #路由 https://example.org/a?x=100%_ -"演示 版" "kind:book"';
  const parsed = parseSearch("kind:doc " + q + " scope:body SOURCE:PUBLISHED");
  assert.equal(parsed.q, q);
  assert.deepEqual(parsed.terms, [
    "Vue  3",
    "C++",
    "#路由",
    "https://example.org/a?x=100%_",
    "kind:book",
  ]);
  assert.deepEqual(parsed.values, {
    kind: "doc",
    scope: "body",
    source: "published",
    mode: "smart",
  });
  assert.equal(
    parseSearch('kind:other -source:draft "scope:body').q,
    'kind:other -source:draft "scope:body',
  );
});

test("筛选器与指令双向同步，移除一个条件不破坏其他条件", () => {
  const raw = 'kind:book "source:draft" -备份 kind:folder scope:path';
  const docs = changeFilter(raw, "kind", "doc");
  assert.equal(docs, 'kind:doc scope:path "source:draft" -备份');
  assert.equal(
    changeFilter(docs, "scope", "all"),
    'kind:doc "source:draft" -备份',
  );
  assert.equal(changeFilter(docs, "kind", "invalid"), docs);
});

test("分页请求传递独立的文集范围，搜索词不会改写参数", () => {
  const text = "kind:doc scope:quick C++ 100%_ &source=draft 😀";
  const path = searchPath({ text, bookId: "a".repeat(32) }, 2, 50);
  const url = new URL(path, "https://example.org");
  assert.equal(url.pathname, "/search");
  assert.deepEqual(Object.fromEntries(url.searchParams), {
    q: "C++ 100%_ &source=draft 😀",
    page: "2",
    pageSize: "50",
    bookId: "a".repeat(32),
    kind: "doc",
    scope: "quick",
    mode: "smart",
  });
  assert.equal(searchPath({ text: "source:published", bookId: "" }, 1, 20), "");
});

test("摘要按字面高亮，优先完整长词并保留原文大小写", () => {
  const text = "<标签>c++ [a].* 组件通信😀</标签>";
  const parts = segments(text, ["C++", "[a].*", "组件", "组件通信", "😀", ""]);
  assert.deepEqual(
    parts.filter((_, i) => i % 2),
    ["c++", "[a].*", "组件通信", "😀"],
  );
  assert.equal(parts.join(""), text);
  assert.deepEqual(segments(text, []), [text]);
});

test("搜索记录按文集及条件去重、限量，只保存发起查询的必要字段", () => {
  const saved = {
    text: " 组件 ",
    bookId: "a",
    body: "私有正文",
    selected: "节点",
  };
  const first = rememberQuery([], saved);
  assert.deepEqual(first, [{ text: "组件", bookId: "a" }]);
  const second = rememberQuery(first, { text: "组件", bookId: "b" });
  const third = rememberQuery(second, saved);
  assert.equal(third.length, 2);
  assert.ok(sameQuery(third[0], saved));
  assert.ok(!sameQuery(third[1], saved));
  assert.equal(rememberQuery(third, { text: "kind:book", bookId: "" }), third);
  assert.deepEqual(
    rememberQuery(third, { text: "文集", bookId: "" }, 2).map((i) => i.text),
    ["文集", "组件"],
  );
});
