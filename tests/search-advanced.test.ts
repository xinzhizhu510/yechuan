import { test } from "node:test";
import assert from "node:assert/strict";
import {
  changeFilter,
  conditionOf,
  parseSearch,
  searchPath,
  segments,
} from "../apps/web/src/search/model.ts";
import {
  changeParts,
  confirmedRequests,
  initialReplacement,
  writable,
  type Candidate,
} from "../apps/web/src/search/replace.ts";

test("拼音、模糊和精确模式可循环切换，智能模式显式传入，保留引号内的文本", () => {
  const original = 'kind:doc "mode:fuzzy" zjtx -组件';
  for (const mode of ["pinyin", "fuzzy", "exact", "smart"]) {
    const text = changeFilter(original, "mode", mode);
    assert.equal(parseSearch(text).values.mode, mode);
    assert.equal(parseSearch(text).q, '"mode:fuzzy" zjtx -组件');
    const url = new URL(
      searchPath({ text, bookId: "" }, 1, 20),
      "https://example.org",
    );
    assert.equal(url.searchParams.get("mode"), mode);
    assert.equal(changeFilter(text, "mode", "smart"), original);
  }
  assert.deepEqual(segments("组件通信指南", ["zjtx", "组件通信"]), [
    "",
    "组件通信",
    "指南",
  ]);
});

test("复用智能文件夹时只向搜索页传递条件，排除记录 ID 和版本等多余信息", () => {
  const folder = {
    name: "前端",
    version: 18,
    id: "f",
    text: "  mode:pinyin zj  ",
    bookId: "b",
  };
  assert.deepEqual(conditionOf(folder), {
    text: "mode:pinyin zj",
    bookId: "b",
  });
});

test("替换默认不转换语法与多词搜索，排除归档、回收站及只读文集", () => {
  const init = (text: string) => initialReplacement({ text, bookId: "" });
  assert.equal(init('mode:fuzzy scope:title "Vue 3"').find, "Vue 3");
  assert.equal(init("scope:title Guide").scope, "title");
  assert.equal(init("one -two").find, "");
  assert.equal(init('one "two three"').find, "");
  const book = {
    id: "a",
    name: "book",
    description: "",
    role: "editor",
    visibility: "private",
    review: true,
    archived: false,
    deleted: false,
    version: 1,
    group: "",
    position: 1,
    pinned: false,
    starred: false,
  } as const;
  assert.ok(writable(book));
  assert.ok(!writable({ ...book, deleted: true }));
  assert.ok(!writable({ ...book, archived: true }));
  assert.ok(!writable({ ...book, role: "reader" }));
});

test("预览仅标亮实际改动，保留替换文本中的美元符号、HTML 和删除空串", () => {
  const rule = { find: "a", replace: "$&", scope: "body" } as const;
  const line = {
    field: "body",
    line: 2,
    before: "$& <a>a",
    after: "$& <$&>$&",
  } as const;
  assert.deepEqual(changeParts(line, rule, true), [
    "$& <",
    "$&",
    ">",
    "$&",
    "",
  ]);
  assert.equal(changeParts(line, rule, false).join(""), line.before);
  assert.equal(
    changeParts(
      { ...line, after: "$& <>" },
      { ...rule, replace: "" },
      true,
    ).join(""),
    "$& <>",
  );
});

test("逐篇确认绑定原版本和预览凭据，拒绝漏选、已提交、无预览与超限项", () => {
  const base: Candidate = {
    bookId: "a",
    bookName: "公开资料",
    nodeId: "doc",
    title: "测试",
    version: 2,
    token: "proof",
    count: 1,
    changes: [{ field: "body", line: 1, before: "old", after: "new" }],
  };
  const items = [
    base,
    { ...base, bookId: "b" },
    { ...base, nodeId: "bad", blocked: "超限" },
    { ...base, nodeId: "saved" },
    { ...base, nodeId: "expired", token: "" },
    { ...base, nodeId: "empty", changes: [] },
  ];
  const rule = { find: "old", replace: "new", scope: "body" } as const;
  const selected = new Set([
    "a/doc",
    "a/bad",
    "a/saved",
    "a/expired",
    "a/empty",
  ]);
  assert.deepEqual(
    confirmedRequests(items, selected, new Set(["a/saved"]), rule),
    [
      {
        ...rule,
        bookId: "a",
        nodeId: "doc",
        version: 2,
        token: "proof",
        confirmed: true,
      },
    ],
  );
});
