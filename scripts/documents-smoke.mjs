import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";

// 使用调用方通过真实登录取得的各账号会话，仅在隔离测试库运行。
export async function testDocuments({
  owner,
  admin,
  editor,
  reader,
  outsider,
  book,
}) {
  const root = `/books/${book.id}/nodes`;
  const path = (id) => `${root}/${id}`;
  const create = async (kind, title, parentId = "", body = "") => {
    const result = await editor(root, { kind, title, parentId, body });
    assert.match(result.id, /^[0-9a-f]{32}$/);
    return result.id;
  };
  const act = (user, id, action, version, extra = {}, status = 200) =>
    user(path(id), { action, version, ...extra }, status);
  const meta = async (user, id) => (await user(root)).find((n) => n.id === id);

  await outsider(root, undefined, 404);
  await reader(root, { title: "禁止创建", kind: "folder" }, 403);
  await editor(
    root,
    { kind: "folder", title: "不应接受正文", body: "正文" },
    400,
  );
  const folder = await create("folder", "测试目录");
  const parent = await create("doc", "不公开的父文档", folder, "私有内容");
  const id = await create("doc", "提交审核的版本", parent, "# 提交时的正文 🌱");
  const sibling = await create("doc", "同级文档", parent);
  await act(editor, folder, "save", 1, { title: "参考资料" });
  assert.equal((await reader(path(folder))).title, "参考资料");
  await act(editor, folder, "move", 2, { parentId: id }, 400);
  await act(editor, sibling, "up", 1);
  assert.ok(
    (await meta(owner, sibling)).position < (await meta(owner, id)).position,
  );
  await act(editor, sibling, "down", 1);
  assert.ok(
    (await meta(owner, sibling)).position > (await meta(owner, id)).position,
  );
  await act(editor, sibling, "move", 1, { parentId: "" });
  assert.equal((await owner(path(sibling))).parentId, "");
  await act(editor, sibling, "move", 1, { parentId: parent });
  await reader(path(id), undefined, 404);
  await outsider(path(id), undefined, 404);
  await act(
    reader,
    id,
    "save",
    1,
    { title: "非法写入", body: "非法正文" },
    403,
  );
  await act(editor, id, "delete", 1, {}, 403);

  // 审核的是提交时的版本。审核期间允许写新草稿，批准后不能公开后写入的内容。
  await act(editor, id, "publish", 1, {}, 409);
  await act(editor, id, "submit", 1);
  await act(editor, id, "approve", 1, { targetVersion: 1 }, 403);
  const op = randomUUID();
  const save = {
    action: "save",
    version: 1,
    title: "草稿私有标题",
    body: "草稿私有正文",
  };
  assert.equal((await editor(path(id), save, 200, op)).version, 2);
  assert.equal((await editor(path(id), save, 409, op)).code, "duplicate");
  assert.equal((await admin(path(id), save, 409)).code, "version_conflict");
  await act(admin, id, "approve", 2, { targetVersion: 2 }, 409);
  await act(admin, id, "approve", 1, { targetVersion: 1 });
  const visible = await reader(path(id));
  assert.equal(visible.title, "提交审核的版本");
  assert.equal(visible.body, "# 提交时的正文 🌱");
  assert.equal(visible.parentId, folder);
  assert.equal(visible.version, 1);
  assert.equal(visible.pending, 0);
  assert.equal(visible.published, 1);
  const readerNodes = await reader(root);
  assert.doesNotMatch(JSON.stringify(readerNodes), /私有|不公开|同级文档/);
  assert.equal(
    readerNodes.some(
      (n) => n.id === parent || n.parentId === parent || "body" in n,
    ),
    false,
  );
  await reader(path(parent), undefined, 404);
  await reader(path(id) + "?version=2", undefined, 403);
  await reader(path(id) + "/history", undefined, 403);
  await act(reader, id, "star", 1, { starred: true });
  assert.equal((await meta(reader, id)).starred, true);
  assert.equal((await meta(editor, id)).starred, false);
  await act(reader, id, "star", 1, { starred: false });
  assert.equal((await meta(reader, id)).starred, false);
  await act(reader, id, "star", 1, { starred: true });
  assert.equal((await meta(reader, id)).starred, true);
  assert.equal((await editor(path(id))).body, save.body);
  const history = await editor(path(id) + "/history");
  assert.deepEqual(
    history.map((v) => v.version),
    [2, 1],
  );
  assert.equal(history[0].author, (await editor("/session")).user.name);
  assert.ok(Number.isFinite(Date.parse(history[0].createdAt)));
  assert.equal((await editor(path(id) + "?version=1")).body, visible.body);
  await act(editor, id, "submit", 2);
  assert.equal((await reader(path(id))).pending, 0);
  await act(owner, id, "reject", 2, { targetVersion: 2 });
  assert.equal((await reader(path(id))).version, 1);
  await act(editor, id, "withdraw", 2, {}, 403);
  await act(admin, id, "withdraw", 2);
  await reader(path(id), undefined, 404);
  assert.equal((await editor(path(id))).withdrawn, true);
  assert.equal(
    (await act(editor, id, "revert", 2, { targetVersion: 1 })).version,
    3,
  );
  await reader(path(id), undefined, 404);
  await act(editor, id, "submit", 3);
  await act(owner, id, "approve", 3, { targetVersion: 3 });
  assert.equal((await reader(path(id))).withdrawn, false);
  assert.equal((await reader(path(id))).body, visible.body);

  // 子树复制为全新草稿，旧发布、个人偏好和历史不随副本继承。
  const copy = await act(editor, parent, "copy", 1, { parentId: "" });
  const children = (await editor(root)).filter((n) => n.parentId === copy.id);
  assert.equal(children.length, 2);
  const clone = children.find((c) => c.title === visible.title);
  assert.ok(clone && clone.id !== id);
  assert.equal(clone.published, 0);
  assert.equal((await editor(path(clone.id))).body, visible.body);
  assert.equal((await editor(path(clone.id) + "/history")).length, 1);
  await reader(path(clone.id), undefined, 404);
  await act(admin, sibling, "delete", 1);
  await act(admin, parent, "delete", 1);
  await reader(path(id), undefined, 404);
  assert.equal(await meta(editor, id), undefined);
  assert.equal((await meta(owner, id)).trashRoot, parent);
  await act(owner, id, "restore", 3, {}, 409);
  await act(owner, sibling, "restore", 1, {}, 409);
  await act(admin, parent, "restore", 1);
  assert.equal((await reader(path(id))).body, visible.body);
  assert.equal((await meta(owner, sibling)).deleted, true);
  await act(owner, sibling, "restore", 1);
  assert.equal((await meta(editor, sibling)).parentId, parent);

  // 保持同一登录会话，撤权后目录和原链接必须立即失效。
  const current = (await owner("/books")).find((b) => b.id === book.id);
  const { user } = await reader("/session");
  await owner(`/books/${book.id}/members`, {
    name: user.name,
    role: "remove",
    version: current.version,
  });
  await reader(root, undefined, 404);
  await reader(path(id), undefined, 404);
  await act(reader, id, "star", 3, { starred: false }, 404);
  console.log("文档树、版本冲突、审核快照、历史恢复、回收站与撤权验证通过。");
  return { id, bookId: book.id, body: visible.body, version: 3 };
}
