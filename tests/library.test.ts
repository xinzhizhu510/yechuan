import { test } from "node:test";
import assert from "node:assert/strict";
import {
  tree,
  ancestors,
  destinations,
  status,
  type Entry,
} from "../apps/web/src/library/model.ts";
const parent: Entry = {
  id: "a",
  title: "指南",
  kind: "doc",
  parentId: "",
  version: 3,
  published: 1,
  pending: 2,
  withdrawn: false,
  deleted: false,
  trashRoot: "",
  starred: false,
  position: 1,
};
const child: Entry = {
  ...parent,
  id: "b",
  parentId: "a",
  kind: "folder",
  title: "目录",
  pending: 0,
  version: 1,
};
const nested: Entry = {
  ...parent,
  id: "c",
  parentId: "b",
  title: "安装指南",
  starred: true,
  pending: 0,
};
const other = { ...child, id: "d", parentId: "" };
const entries = [nested, child, parent, other];
test("父文档与纯目录可以混排，移动排除自身和整棵子树", () => {
  assert.deepEqual(ancestors(nested, entries), [parent, child]);
  assert.deepEqual(destinations(entries, parent), [other]);
  assert.deepEqual(tree(entries, "all", "").get("a"), [child]);
  assert.deepEqual(tree(entries, "all", "指南").get(""), [parent, nested]);
  assert.deepEqual(tree(entries, "starred", "").get(""), [nested]);
  assert.deepEqual(tree(entries, "drafts", "").get(""), [parent, nested]);
  assert.deepEqual(tree(entries, "pending", "").get(""), [parent]);
});
test("回收站只显示每批删除的根节点，已删除收藏不会出现在常规列表", () => {
  const bin = entries.map((n) => ({
    ...n,
    deleted: true,
    trashRoot: n.id === "d" ? "d" : "a",
  }));
  assert.deepEqual(
    tree(bin, "trash", "")
      .get("")
      ?.map((n) => n.id),
    ["a", "d"],
  );
  assert.equal(tree(bin, "starred", "").size, 0);
  assert.equal(tree(bin, "all", "").size, 0);
});
test("区分送审快照、后续草稿和撤下状态", () => {
  assert.equal(status(parent), "待审核 · 有新修改");
  assert.equal(status(nested), "有未发布修改");
  assert.equal(status({ ...nested, published: 0, withdrawn: true }), "已撤下");
  assert.equal(status({ ...nested, published: 0 }), "草稿");
});
