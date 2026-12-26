import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";

const root = "/search/folders";
const globalFolder = {
  name: "智能清单 🌱",
  text: 'mode:smart kind:doc "Vue 3" C++ -示例',
  bookId: "",
};

// 同时发起两份写请求，验证事务竞争时只有一份成功，且另一份报告指定冲突。
async function race(requests, code) {
  const attempts = await Promise.allSettled(requests);
  assert.equal(attempts.filter((r) => r.status === "fulfilled").length, 1);
  const { reason } = attempts.find((r) => r.status === "rejected");
  assert.equal(reason.actual, 409, reason.message);
  assert.ok(reason.message.includes(code), reason.message);
}

export async function testFolders(
  { owner, editor, reader, outsider },
  anonymous,
) {
  await anonymous(root, undefined, 401);
  await anonymous(root, globalFolder, 401);
  assert.deepEqual(await owner(root), []);
  for (const bad of [
    { name: "   " },
    { name: "页".repeat(65) },
    { text: "   " },
    { text: "页".repeat(257) },
    { bookId: "bad" },
    { userId: "other" },
    { slot: 1 },
    { body: "无关字段" },
  ])
    await owner(root, { ...globalFolder, ...bad }, 400);
  const op = randomUUID();
  const { id } = await owner(root, globalFolder, 200, op);
  assert.match(id, /^[a-f0-9]{32}$/);
  assert.equal((await owner(root, globalFolder, 409, op)).code, "duplicate");
  assert.equal(
    (
      await owner(
        root,
        { ...globalFolder, name: " " + globalFolder.name + " " },
        409,
      )
    ).code,
    "folder_name_taken",
  );
  const saved = { ...globalFolder, id, version: 1 };
  assert.deepEqual(await owner(root), [saved]);
  const resource = root + "/" + id;
  await owner(resource, { action: "bad", version: 1 }, 400);
  await owner(resource, { action: "delete", version: 0 }, 400);
  const update = { ...globalFolder, action: "update", version: 1 };
  const remove = { action: "delete", version: 1 };
  for (const other of [reader, editor, outsider]) {
    assert.deepEqual(await other(root), []);
    await other(resource, update, 404);
    await other(resource, remove, 404);
  }

  const { id: bookId } = await owner("/books", {
    name: "智能文件夹授权演练",
    visibility: "members",
  });
  const book = "/books/" + bookId;
  const name = (await reader("/session")).user.name;
  const scoped = { name: globalFolder.name, text: "星河巡检", bookId };
  await reader(root, scoped, 404);
  await owner(book + "/members", { name, role: "reader", version: 1 });
  const { id: personal } = await reader(root, scoped);
  const path = root + "/" + personal;
  const versionOne = { id: personal, ...scoped, version: 1 };
  assert.deepEqual(await reader(root), [versionOne]);
  // 系统管理员和文集所有者都不能访问其他成员的个人文件夹。
  assert.deepEqual(await owner(root), [saved]);
  await owner(path, remove, 404);
  await outsider(root, scoped, 404);
  const query = () =>
    reader("/search?" + new URLSearchParams({ q: scoped.text, bookId }));
  assert.equal((await query()).total, 0);
  const { id: node } = await owner(book + "/nodes", {
    kind: "doc",
    title: scoped.text,
    body: "新建后才出现",
  });
  assert.equal((await query()).total, 0);
  await owner(book + "/nodes/" + node, { action: "publish", version: 1 });
  assert.equal((await query()).total, 1);
  assert.deepEqual(await reader(root), [versionOne]);

  // 失去原范围后，旧客户端也不得用清空范围的方式取回条件。
  await owner(book + "/members", { name, role: "remove", version: 2 });
  assert.deepEqual(await reader(root), []);
  await reader(path, update, 404);
  await reader(path, remove, 404);
  assert.equal((await query()).total, 0);
  await owner(book + "/members", { name, role: "reader", version: 3 });
  assert.deepEqual(await reader(root), [versionOne]);
  await owner(book, { action: "delete", version: 4 });
  assert.deepEqual(await reader(root), []);
  await owner(root, { ...scoped, name: "已删除文集" }, 404);
  await owner(book, { action: "restore", version: 5 });
  assert.deepEqual(await reader(root), [versionOne]);

  await race([reader(path, update), reader(path, update)], "folder_conflict");
  assert.deepEqual(await reader(root), [
    { id: personal, ...globalFolder, version: 2 },
  ]);
  await reader(path, remove, 409);
  const { id: privateID } = await owner("/books", {
    name: "私有智能文件夹范围",
    visibility: "private",
  });
  await reader(path, { ...update, version: 2, bookId: privateID }, 404);
  await reader(path, { ...update, version: 2, ...scoped });
  assert.deepEqual(await reader(root), [{ ...versionOne, version: 3 }]);
  await reader(path, { ...remove, version: 3 });
  assert.deepEqual(await reader(root), []);
  await reader(path, { ...remove, version: 3 }, 404);

  // 名称独立，配额独立。两次并发申请最后一个空位，删除后该空位可以复用。
  const slot = (i) => ({ ...globalFolder, name: "独立查询 " + i });
  for (let i = 1; i <= 29; i++) await editor(root, slot(i));
  await race([editor(root, slot(30)), editor(root, slot(31))], "folder_limit");
  const all = await editor(root);
  assert.equal(all.length, 30);
  const first = root + "/" + all[0].id;
  await editor(first, { ...update, name: all[1].name }, 409);
  await editor(first, remove);
  await editor(root, slot(32));
  assert.equal((await editor(root)).length, 30);
  assert.deepEqual(await owner(root), [saved]);
  console.log(
    "智能文件夹按账号隔离、查询刷新、文集撤权、并发版本与配额验证通过。",
  );
}
