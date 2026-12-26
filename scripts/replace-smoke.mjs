import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";

const preview = "/search/replace/preview";
const apply = "/search/replace/apply";
const find = "海湾A%_潮汐",
  replace = "海湾B🌱";
const terms = { find, replace, scope: "all" };
const query = { ...terms, bookIds: [], page: 1, pageSize: 10 };

function confirmed(item, params = terms) {
  const { bookId, nodeId, version, token } = item;
  assert.ok(token);
  return { ...params, bookId, nodeId, version, token, confirmed: true };
}

export async function testReplace(
  { owner, editor, reader, outsider },
  anonymous,
) {
  await anonymous(preview, query, 401);
  await anonymous(apply, {}, 401);
  for (const bad of [
    { find: "" },
    { replace: null },
    { replace: undefined },
    { replace: find },
    { bookIds: ["bad"] },
    { page: 0 },
    { pageSize: 21 },
    { scope: "path" },
  ])
    await editor(preview, { ...query, ...bad }, 400);

  const editorName = (await editor("/session")).user.name;
  const readerName = (await reader("/session")).user.name;
  const title = find + " 指南";
  const body = "导言\n" + find + " " + find + "\n海湾a%_潮汐\n海湾AXX潮汐";
  async function createBook(name, review) {
    const { id } = await owner("/books", {
      name,
      visibility: "members",
      review,
    });
    const root = "/books/" + id;
    await owner(root + "/members", {
      name: editorName,
      role: "editor",
      version: 1,
    });
    await owner(root + "/members", {
      name: readerName,
      role: "reader",
      version: 2,
    });
    const nodes = root + "/nodes";
    const { id: nodeId } = await editor(nodes, { kind: "doc", title, body });
    const path = nodes + "/" + nodeId;
    if (review) {
      await editor(path, { action: "submit", version: 1 });
      await owner(path, { action: "approve", targetVersion: 1, version: 1 });
      await editor(path, {
        action: "save",
        title,
        body: body + "\n待审核",
        version: 1,
      });
      await editor(path, { action: "submit", version: 2 });
    } else await editor(path, { action: "publish", version: 1 });
    return { id, root, nodes, path, nodeId };
  }
  const a = await createBook("替换演练甲", true);
  const b = await createBook("替换演练乙", false);
  const { id: hidden } = await owner("/books", {
    name: "替换演练私密",
    visibility: "private",
  });
  const privateRoot = "/books/" + hidden + "/nodes";
  const { id: privateNode } = await owner(privateRoot, {
    kind: "doc",
    title,
    body,
  });
  await editor(a.nodes, { kind: "folder", title });
  const { id: trash } = await editor(a.nodes, { kind: "doc", title, body });
  await owner(a.nodes + "/" + trash, { action: "delete", version: 1 });

  // 所有范围只统计可写文集中的有效文档。指定范围中有任何失权项时整批拒绝。
  for (const actor of [reader, outsider])
    assert.equal((await actor(preview, query)).total, 0);
  assert.equal((await owner(preview, query)).total, 3);
  // 同一篇预览同时收到两个独立的确认请求，只有首个写入可以成功。
  const privatePage = await owner(preview, {
    ...query,
    bookIds: [hidden],
    scope: "title",
  });
  const once = confirmed(privatePage.items[0], { ...terms, scope: "title" });
  const race = await Promise.all(
    [1, 2].map(async () => {
      try {
        return await owner(apply, once);
      } catch (e) {
        if (e.actual === 409 && e.message.includes("version_conflict"))
          return "conflict";
        throw e;
      }
    }),
  );
  assert.equal(race.filter((v) => v === "conflict").length, 1);
  const changed = await owner(privateRoot + "/" + privateNode);
  assert.equal(changed.version, 2);
  assert.equal(changed.title, replace + " 指南");
  assert.equal(changed.body, body);
  await editor(preview, { ...query, bookIds: [a.id, hidden] }, 403);
  await reader(preview, { ...query, bookIds: [a.id] }, 403);
  await editor(preview, { ...query, bookIds: [a.id, a.id] }, 400);
  const scoped = { ...query, bookIds: [a.id, b.id], pageSize: 1 };
  const pages = [];
  for (const page of [1, 2, 3]) {
    const result = await editor(preview, { ...scoped, page });
    assert.equal(result.page, page);
    assert.equal(result.pageSize, 1);
    assert.equal(result.total, 2);
    assert.equal(result.items.length, page === 3 ? 0 : 1);
    pages.push(...result.items);
  }
  const current = await editor(preview, query);
  assert.equal(current.total, 2);
  assert.deepEqual(
    pages.map((x) => x.nodeId),
    current.items.map((x) => x.nodeId),
  );
  const first = pages.find((x) => x.bookId === a.id);
  const second = pages.find((x) => x.bookId === b.id);
  assert.equal(first.count, 3);
  assert.equal(first.version, 2);
  assert.equal(second.version, 1);
  assert.deepEqual(first.changes, [
    { field: "title", line: 1, before: title, after: replace + " 指南" },
    {
      field: "body",
      line: 2,
      before: find + " " + find,
      after: replace + " " + replace,
    },
  ]);
  assert.equal((await editor(a.path)).version, 2);
  const command = confirmed(first);
  await editor(apply, { ...command, confirmed: false }, 400);
  for (const modified of [
    { token: "" },
    { replace: "绕过预览" },
    { scope: "body" },
  ])
    assert.equal(
      (await editor(apply, { ...command, ...modified }, 409)).code,
      "replace_preview",
    );
  await owner(apply, command, 409);
  await reader(apply, command, 403);
  await outsider(apply, command, 404);
  assert.equal((await editor(a.path)).version, 2);

  // 第一篇替换并发起新草稿，待审和线上仍各自绑定原来的版本。
  const op = randomUUID();
  assert.deepEqual(await editor(apply, command, 200, op), {
    version: 3,
    count: 3,
  });
  assert.equal((await editor(apply, command, 409, op)).code, "duplicate");
  assert.equal((await editor(apply, command, 409)).code, "version_conflict");
  const draft = await editor(a.path);
  assert.equal(draft.body, body.replaceAll(find, replace) + "\n待审核");
  assert.equal(draft.title, replace + " 指南");
  assert.equal(draft.published, 1);
  assert.equal(draft.pending, 2);
  assert.equal((await reader(a.path)).body, body);
  assert.equal((await reader(a.path)).title, title);
  assert.equal((await editor(b.path)).version, 1);
  await owner(a.path, { action: "approve", version: 3, targetVersion: 2 });
  assert.equal((await reader(a.path)).body, body + "\n待审核");
  assert.equal((await editor(a.path)).version, 3);
  await editor(a.path, { action: "revert", version: 3, targetVersion: 1 });
  assert.equal((await editor(a.path)).body, body);
  assert.equal((await editor(a.path)).published, 2);

  // 另一篇单独确认。先覆盖一次旧版本，断言预览不能覆盖并发保存。
  await editor(b.path, {
    action: "save",
    version: 1,
    title,
    body: body + "\n并发写入",
  });
  assert.equal(
    (await editor(apply, confirmed(second), 409)).code,
    "version_conflict",
  );
  const remove = { find, replace: "", scope: "body" };
  const deletion = await editor(preview, {
    ...query,
    ...remove,
    bookIds: [b.id],
  });
  assert.equal(deletion.total, 1);
  const item = deletion.items[0];
  assert.equal(item.count, 2);
  assert.deepEqual(await editor(apply, confirmed(item, remove)), {
    version: 3,
    count: 2,
  });
  assert.equal((await editor(b.path)).title, title);
  assert.equal(
    (await editor(b.path)).body,
    body.replaceAll(find, "") + "\n并发写入",
  );
  assert.equal((await reader(b.path)).body, body);

  for (const options of [
    { find: title, replace: "", scope: "title" },
    {
      find: "并发写入",
      replace:
        "[无效文件](/api/books/" + a.id + "/assets/" + "a".repeat(32) + ")",
      scope: "body",
    },
  ]) {
    const blocked = await editor(preview, {
      ...query,
      ...options,
      bookIds: [b.id],
    });
    assert.equal(blocked.total, 1);
    assert.ok(blocked.items[0].blocked);
    assert.equal(blocked.items[0].token, undefined);
    assert.deepEqual(blocked.items[0].changes, []);
  }

  // 查询后撤权和归档，原凭据都不能继续写入。
  const before = await editor(preview, query);
  const forA = confirmed(before.items.find((x) => x.bookId === a.id));
  const forB = confirmed(before.items.find((x) => x.bookId === b.id));
  await owner(a.root + "/members", {
    name: editorName,
    role: "remove",
    version: 3,
  });
  await editor(apply, forA, 404);
  await owner(b.root, { action: "archive", version: 3 });
  await editor(apply, forB, 403);
  await editor(preview, { ...query, bookIds: [b.id] }, 403);
  assert.equal((await editor(preview, query)).total, 0);
  assert.equal((await owner(a.path)).version, 4);
  assert.equal((await owner(b.path)).version, 3);
  console.log(
    "跨文集替换逐篇预览、授权、并发、快照保留、历史恢复、重复提交与撤权验证通过。",
  );
}
