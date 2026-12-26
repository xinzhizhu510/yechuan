import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";

// 使用独立文集。文档用例传入的文集和成员仅在首尾读取，便于复核隔离性。
export async function testBooks({
  owner,
  admin,
  editor,
  reader,
  outsider,
  book,
}) {
  const baseline = await owner("/books/" + book.id + "/members");
  const identities = await Promise.all(
    [owner, admin, editor, reader, outsider].map(
      async (request) => (await request("/session")).user,
    ),
  );
  const [root, manager, author, visitor, other] = identities;
  assert.equal(new Set(identities.map((user) => user.id)).size, 5);
  assert.equal(root.admin, true);
  assert.equal(author.canCreate, false);
  const data = {
    name: "文集权限验证🌊",
    description: "与文档验证分开",
    visibility: "private",
    review: true,
  };
  const grant = "/users/" + author.id;
  await editor("/users", undefined, 403);
  await admin(grant, { canCreate: true }, 403);
  await editor("/books", data, 403);
  await owner(grant, { canCreate: true });
  await editor("/books", data, 403);
  await owner.setCreator(author, true);
  let id;
  try {
    assert.equal((await editor("/session")).user.canCreate, true);
    const op = randomUUID();
    ({ id } = await editor("/books", data, 200, op));
    assert.match(id, /^[0-9a-f]{32}$/);
    assert.equal((await editor("/books", data, 409, op)).code, "duplicate");
  } finally {
    await owner.setCreator(author, false);
    await owner(grant, { canCreate: false });
  }
  assert.equal((await editor("/session")).user.canCreate, false);
  await editor("/books", data, 403);

  // 收回创建资格不撤销既有文集所有权，系统管理员不自动获得内容访问权。
  const path = "/books/" + id;
  const members = path + "/members";
  const nodes = path + "/nodes";
  const getBook = async (request) =>
    (await request("/books")).find((item) => item.id === id);
  const original = await getBook(editor);
  assert.equal(original.role, "owner");
  assert.equal(original.version, 1);
  for (const request of [owner, admin, reader, outsider]) {
    assert.equal(await getBook(request), undefined);
    await request(nodes, undefined, 404);
  }
  let version = original.version;
  const change = async (request, action, fields = {}, status = 200) => {
    await request(path, { action, version, ...fields }, status);
    if (status === 200 && action !== "preference") version++;
  };
  const member = async (request, user, role, status = 200) => {
    await request(members, { name: user.name, role, version }, status);
    if (status === 200) version++;
  };
  const scope = (visibility) =>
    change(editor, "update", { ...data, visibility });
  // GORM 的结构体更新默认跳过零值，确认用户主动清空的字段确实落库。
  await change(editor, "update", { ...data, description: "", review: false });
  const cleared = await getBook(editor);
  assert.equal(cleared.description, "");
  assert.equal(cleared.review, false);
  await member(editor, visitor, "reader", 409);
  await scope("members");
  assert.equal((await getBook(editor)).review, true);
  await member(editor, manager, "admin");
  await member(admin, visitor, "reader");
  await member(admin, other, "admin", 403);
  await member(admin, manager, "remove", 403);
  await member(admin, author, "editor", 403);
  await member(reader, other, "reader", 403);
  await reader(members, undefined, 403);
  assert.equal((await getBook(reader)).role, "reader");
  await member(admin, visitor, "editor");
  assert.equal((await getBook(reader)).role, "editor");
  assert.equal((await editor(members)).length, 3);
  await editor(path, { action: "archive", version: version - 1 }, 409);
  await change(admin, "delete", {}, 403);
  await change(admin, "transfer", { name: manager.name }, 403);

  const mine = { group: "个人分组", pinned: true, starred: true, position: 13 };
  await change(reader, "preference", mine);
  const personal = await getBook(reader);
  assert.deepEqual(personal, { ...personal, ...mine, version });
  const reset = { group: "", pinned: false, starred: false, position: 0 };
  await change(reader, "preference", reset);
  assert.deepEqual(await getBook(reader), { ...personal, ...reset });
  await change(reader, "preference", mine);
  for (const request of [editor, admin]) {
    const item = await getBook(request);
    assert.deepEqual(item, {
      ...item,
      group: "",
      pinned: false,
      starred: false,
      position: 0,
      version,
    });
  }
  await member(admin, visitor, "remove");
  assert.equal(await getBook(reader), undefined);
  await reader(nodes, undefined, 404);
  await change(reader, "preference", mine, 404);

  await scope("team");
  assert.equal((await getBook(outsider)).role, "reader");
  assert.equal((await getBook(admin)).role, "admin");
  const draft = {
    kind: "doc",
    title: "私有草稿",
    body: "仅供授权用户",
    parentId: "",
  };
  await outsider(nodes, draft, 403);
  await scope("private");
  assert.equal(await getBook(admin), undefined);
  await scope("members");
  assert.deepEqual(await editor(members), [
    {
      id: author.id,
      name: author.name,
      nickname: author.nickname,
      role: "owner",
    },
  ]);
  await member(editor, visitor, "reader");
  await change(editor, "transfer", { name: visitor.name });
  assert.equal((await getBook(reader)).role, "owner");
  assert.equal((await getBook(editor)).role, "admin");
  await change(editor, "archive", {}, 403);
  await change(reader, "archive");
  assert.equal((await getBook(editor)).archived, true);
  await reader(nodes, draft, 403);
  await member(reader, manager, "editor", 403);
  await change(reader, "unarchive");
  const created = await reader(nodes, draft);
  await change(reader, "delete");
  assert.equal((await getBook(reader)).deleted, true);
  assert.equal(await getBook(editor), undefined);
  await editor(nodes, undefined, 404);
  await reader(nodes + "/" + created.id, undefined, 404);
  await change(reader, "restore");
  assert.equal((await getBook(reader)).version, version);
  assert.equal((await editor(nodes + "/" + created.id)).body, draft.body);
  await change(reader, "delete");
  assert.deepEqual(await owner("/books/" + book.id + "/members"), baseline);
  console.log(
    "文集权限、创建资格、角色调整、个人偏好、归档、转让及删除恢复通过。",
  );
}
