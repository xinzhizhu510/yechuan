import { createHash, randomUUID } from "node:crypto";
import assert from "node:assert/strict";
import { collection, sampleBundle, logo, list } from "./mrdoc-fixture.mjs";

// 附加未引用文件，验证超出普通 JSON 请求预算的多段原件及回收范围。
const source = sampleBundle([
  ["media/archive.bin", Buffer.alloc(8 << 20, 0x55)],
]);
const preview = "/imports/preview",
  confirm = "/imports/confirm";
function form(
  data = source,
  token = "",
  name = collection,
  filename = collection + ".zip",
) {
  const f = new FormData();
  f.append("file", new Blob([data]), filename);
  if (token) {
    f.append("token", token);
    f.append("name", name);
  }
  return f;
}
export async function testTransfers(
  { owner, reader, editor, outsider },
  anonymous,
) {
  const initial = (await owner("/books")).length;
  await anonymous(preview, form(), 401);
  await reader(preview, form(), 403);
  await owner(preview, {}, 415);
  await owner(preview, form(Buffer.from("broken")), 400);
  const duplicate = form();
  duplicate.append("file", new Blob(["abc"]), "another.md");
  await owner(preview, duplicate, 400);
  const { report: before, token } = await owner(preview, form());
  assert.equal(before.format, "mrdoc");
  assert.equal(before.bookId, "");
  assert.equal(before.documents, 5);
  assert.equal(before.assets, 2);
  assert.deepEqual(
    before.items.map((x) => x.parent),
    [-1, 0, 0, -1, -1],
  );
  assert.deepEqual(before.issues.map((x) => x.code).sort(), [
    "duplicate_title",
    "missing_resource",
    "unused_file",
  ]);
  assert.equal(
    before.sha256,
    createHash("sha256").update(source).digest("hex"),
  );
  assert.equal((await owner("/books")).length, initial);
  await owner(confirm, form(source, token, "审核资料"), 409);
  const changed = await owner(
    confirm,
    form(Buffer.from("changed"), token),
    409,
  );
  assert.equal(changed.code, "import_preview_expired");
  const user = (await editor("/session")).user;
  await owner.setCreator(user, true);
  try {
    const theirs = await editor(preview, form());
    await editor(confirm, form(source, token), 409);
    await owner.setCreator(user, false);
    await editor(confirm, form(source, theirs.token), 403);
  } finally {
    await owner.setCreator(user, false);
  }
  const op = randomUUID();
  const pair = await Promise.all(
    [0, 1].map(async () => {
      try {
        return await owner(confirm, form(source, token), 200, op);
      } catch (e) {
        if (e.actual === 409 && e.message.includes("duplicate")) return null;
        throw e;
      }
    }),
  );
  assert.equal(pair.filter(Boolean).length, 1);
  const after = pair.find(Boolean);
  assert.equal(
    (await owner(confirm, form(source, token, "新的名称"), 409)).code,
    "duplicate",
  );
  const books = await owner("/books");
  assert.equal(books.length, initial + 1);
  const book = books.find((b) => b.id === after.bookId);
  assert.equal(book.visibility, "private");
  assert.equal(book.name, collection);
  assert.ok(after.createdAt);
  assert.equal(
    (await owner(preview, form())).report.name,
    collection + "（2）",
  );
  const path = "/books/" + book.id;
  const nodes = path + "/nodes";
  await outsider(path + "/export", undefined, 404);
  await outsider(path + "/import/source", undefined, 404);
  await anonymous(path + "/export", undefined, 401);
  assert.deepEqual((await owner(path + "/import")).report, after);
  assert.deepEqual((await owner(path + "/import/source")).bytes, source);
  await owner(path + "/export", undefined, 400);
  await owner(path + "/export?scope=download", undefined, 400);
  const tree = await owner(nodes);
  assert.equal(tree.length, 5);
  assert.ok(tree.every((n) => !n.published && n.version === 1));
  const [root, child, dev] = after.items;
  assert.equal(tree.find((n) => n.id === child.id).parentId, root.id);
  const at = nodes + "/" + root.id;
  const doc = await owner(at);
  assert.ok(doc.body.includes("#book/" + book.id + "/" + child.id));
  assert.ok(doc.body.includes("#book/" + book.id + "/" + dev.id));
  const media = doc.body.match(
    /\/api\/books\/[a-f0-9]{32}\/assets\/[a-f0-9]{32}/g,
  );
  assert.equal(media.length, 2);
  for (const [i, file] of media.entries())
    assert.deepEqual((await owner(file.slice(4))).bytes, [logo, list][i]);
  const latestDownload = await owner(path + "/export?scope=latest");
  assert.equal(latestDownload.headers.get("content-type"), "application/zip");
  assert.ok(
    decodeURIComponent(
      latestDownload.headers.get("content-disposition"),
    ).includes("-页川-含草稿.zip"),
  );
  const latest = latestDownload.bytes;
  const check = await owner(preview, form(latest));
  assert.equal(check.report.format, "yechuan");
  assert.equal(check.report.assets, 2);
  assert.deepEqual(
    check.report.items.map((x) => [x.title, x.parent]),
    after.items.map((x) => [x.title, x.parent]),
  );
  const copy = await owner(confirm, form(latest, check.token, "回导副本"));
  const copied = await owner(
    "/books/" + copy.bookId + "/nodes/" + copy.items[0].id,
  );
  assert.ok(
    copied.body.includes("#book/" + copy.bookId + "/" + copy.items[1].id),
  );
  assert.ok(!copied.body.includes(book.id));
  assert.deepEqual(
    (
      await owner(
        copied.body
          .match(/\/api\/books\/[a-f0-9]{32}\/assets\/[a-f0-9]{32}/)[0]
          .slice(4),
      )
    ).bytes,
    logo,
  );
  await owner(path, {
    action: "update",
    name: collection,
    visibility: "members",
    version: 1,
  });
  const grant = async (actor, role, version) =>
    owner(path + "/members", {
      name: (await actor("/session")).user.name,
      role,
      version,
    });
  await grant(reader, "reader", 2);
  await grant(editor, "editor", 3);
  await reader(path + "/export?scope=latest", undefined, 403);
  await editor(path + "/import/source", undefined, 403);
  await reader(path + "/import", undefined, 403);
  await editor(path + "/export?scope=latest");
  await owner(at, { action: "publish", version: 1 });
  await owner(at, {
    action: "save",
    version: 1,
    title: "仅草稿标题",
    body: "仅草稿正文",
  });
  const published = await reader(path + "/export");
  assert.match(published.headers.get("content-disposition"), /^attachment;/);
  const p = await owner(preview, form(published.bytes));
  assert.equal(p.report.documents, 1);
  assert.equal(p.report.items[0].title, root.title);
  assert.equal(p.report.assets, 2);
  const solo = await owner(
    confirm,
    form(published.bytes, p.token, "只读版回导"),
  );
  const body = (
    await owner("/books/" + solo.bookId + "/nodes/" + solo.items[0].id)
  ).body;
  assert.ok(
    body.includes("欢迎加入团队") &&
      !body.includes("仅草稿正文") &&
      !body.includes(child.id),
  );
  await owner(at, { action: "withdraw", version: 2 });
  await reader(path + "/export", undefined, 400);
  await owner(nodes + "/" + child.id, { action: "publish", version: 1 });
  const single = await owner(
    preview,
    form((await reader(path + "/export")).bytes),
  );
  assert.equal(single.report.items[0].parent, -1);
  assert.equal(single.report.assets, 0);
  assert.equal(single.report.documents, 1);
  await grant(reader, "remove", 4);
  await reader(path + "/export", undefined, 404);
  // 转让副本后，前所有者和新所有者都不能借导入记录取得旧稿。
  const other = "/books/" + copy.bookId;
  await owner(other, {
    action: "update",
    name: "回导副本",
    visibility: "members",
    version: 1,
  });
  await owner(other + "/members", {
    name: user.name,
    version: 2,
    role: "editor",
  });
  await owner(other, { action: "transfer", name: user.name, version: 3 });
  await owner(other + "/import/source", undefined, 403);
  assert.equal((await editor(other + "/import")).report, null);
  await editor(other + "/import/source", undefined, 404);
  console.log(
    "MrDoc 目录、重名与缺失资源、私有草稿、确认去重、原件、导出权限、撤权和 ZIP 回导通过。",
  );
}

export async function verifyTransfer(owner) {
  const item = (await owner("/books")).find((b) => b.name === collection);
  const root = "/books/" + item.id + "/import";
  const { report } = await owner(root);
  assert.equal(
    report.sha256,
    createHash("sha256").update(source).digest("hex"),
  );
  assert.deepEqual((await owner(root + "/source")).bytes, source);
  console.log("重建后迁移报告和原始压缩包逐字节核对通过。");
}

// 单独的 MySQL 测试库和内存 COS。失败、重试和切换写入模式均走真实认证接口。
export async function verifyStorage(owner, mode) {
  const name = "双存储文集";
  const op = "93fb62dd-c861-4f6f-8817-f92931c359bd";
  const archive = sampleBundle();
  if (mode === "storage-failure" || mode === "storage-local") {
    const { token } = await owner(preview, form(archive));
    const failed = mode === "storage-failure";
    const result = await owner(
      confirm,
      form(archive, token, name),
      failed ? 503 : 200,
      op,
    );
    if (failed) assert.equal(result.code, "file_storage_unavailable");
    assert.equal(
      (await owner("/books")).filter((b) => b.name === name).length,
      failed ? 0 : 1,
    );
    return;
  }
  const book = (await owner("/books")).find((b) => b.name === name);
  const root = "/books/" + book.id;
  assert.deepEqual((await owner(root + "/import/source")).bytes, archive);
  const { report } = await owner(root + "/import");
  const path = root + "/nodes/" + report.items[0].id;
  const doc = await owner(path);
  const local = doc.body.match(
    /\/api\/books\/[a-f0-9]{32}\/assets\/[a-f0-9]{32}/,
  )[0];
  assert.deepEqual((await owner(local.slice(4))).bytes, logo);
  const bundle = root + "/export?scope=latest";
  if (mode === "storage-mixed") {
    const cloud = await owner(path + "/assets", {
      name: "新附件.txt",
      data: list.toString("base64"),
    });
    await owner(path, {
      action: "save",
      title: doc.title,
      version: doc.version,
      body: doc.body + "\n\n[新附件](" + cloud.url + ")",
    });
    const result = await owner(preview, form((await owner(bundle)).bytes));
    assert.equal(result.report.assets, 3);
    return;
  }
  const remote = doc.body.match(/\[新附件\]\(([^)]+)\)/)[1].slice(4);
  const expected =
    mode === "storage-corrupt" ? "file_integrity" : "file_storage_unavailable";
  for (const target of [remote, bundle]) {
    assert.equal((await owner(target, undefined, 503)).code, expected);
  }
}

export async function verifyImportRollback(owner, retry) {
  const name = "迁移事务回滚";
  const data = Buffer.from("独立 Markdown 草稿");
  const filename = "笔记.md";
  const { token } = await owner(preview, form(data, "", name, filename));
  const op = "3d9870e1-58fe-4cb6-b4e3-77ed8583f8f4";
  const result = await owner(
    confirm,
    form(data, token, name, filename),
    retry ? 200 : 500,
    op,
  );
  if (retry) assert.equal(result.format, "markdown");
  else assert.equal(result.code, "internal_error");
  assert.equal(
    (await owner("/books")).filter((b) => b.name === name).length,
    retry ? 1 : 0,
  );
}
