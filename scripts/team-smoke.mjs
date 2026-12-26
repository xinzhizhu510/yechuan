import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { checkAccounts } from "./accounts-smoke.mjs";
import { checkSpaces } from "./spaces-smoke.mjs";
import { checkIsolation } from "./isolation-smoke.mjs";
import { testBooks } from "./books-smoke.mjs";
import { testDocuments } from "./documents-smoke.mjs";
import {
  testComments,
  verifyCommentRollback,
  verifyRestartedComments,
} from "./comments-smoke.mjs";
import { testAssets, verifyRestartedAsset } from "./assets-smoke.mjs";
import { testSearch } from "./search-smoke.mjs";
import { testFolders } from "./folder-smoke.mjs";
import { testReplace } from "./replace-smoke.mjs";
import { testShares, verifyRestartedShare } from "./share-smoke.mjs";
import { checkStorageResponse, verifyStorageAdmin } from "./storage-smoke.mjs";
import { verifyMigrations } from "./migration-smoke.mjs";
import {
  testTransfers,
  verifyTransfer,
  verifyImportRollback,
  verifyStorage,
} from "./transfer-smoke.mjs";
const { YECHUAN_SETUP_CODE: code, SMOKE_PASSWORD: password } = process.env;
const base = process.argv[2];
assert.match(base, /^http:\/\/127\.0\.0\.1:\d+$/);
assert.ok(code && password);
let spaceId = "";
const spaceName = "验收团队";
async function actor(path, body) {
  const session = client();
  const json = await session(path, body);
  session.user = json.user ?? json;
  session.recoveryCode = json.recoveryCode;
  return session;
}
function client() {
  let cookie = "";
  const request = async (
    path,
    data,
    status = 200,
    operation = randomUUID(),
    workspace = spaceId,
  ) => {
    const multipart = data instanceof FormData;
    const res = await fetch(base + "/api" + path, {
      method: data === undefined ? "GET" : "POST",
      headers: {
        ...(multipart ? {} : { "Content-Type": "application/json" }),
        "X-Operation-Id": operation,
        ...(workspace ? { "X-Space-Id": workspace } : {}),
        Cookie: cookie,
        Origin: base,
      },
      body: multipart ? data : JSON.stringify(data),
      redirect: "error",
      signal: AbortSignal.timeout(15000),
    });
    if (
      data === undefined &&
      (path.includes("/assets/") ||
        path.includes("/export") ||
        path.endsWith("/import/source")) &&
      res.status === 200
    ) {
      assert.equal(res.headers.get("cache-control"), "no-store");
      assert.equal(status, 200, "不应读到受限文件");
      return {
        headers: res.headers,
        bytes: Buffer.from(await res.arrayBuffer()),
      };
    }
    const json = await res.json();
    if (path.startsWith("/admin/storage")) checkStorageResponse(res, json);
    if (path.startsWith("/admin/storage/migrations"))
      assert.ok(
        !/"(bucket|region|prefix|objectKey|sourceKey|name|fileName|content|sha256)":|yechuan\/|test-docs-1250000000|草图\.png|切换后的文件内容/i.test(
          JSON.stringify(json),
        ),
        "迁移接口泄露存储位置或文件信息",
      );
    assert.equal(
      res.status,
      status,
      path + " " + (json.code || "") + " " + (json.message || ""),
    );
    if (status >= 400) {
      assert.equal(res.headers.get("X-Request-Id"), json.requestId);
      assert.ok(json.code);
    }
    if (path === "/setup" || path === "/login" || path === "/register") {
      if (status === 200) {
        const session = res.headers.get("Set-Cookie");
        assert.match(session, /HttpOnly/);
        cookie = session.split(";")[0];
        if (path === "/login" && json.admin && !spaceId) {
          const { items } = await request("/spaces");
          spaceId = items.find((s) => s.name === spaceName)?.id ?? "";
        }
      }
    }
    // 故意保留旧 Cookie 以验证服务端已注销。
    return json;
  };
  request.inSpace = (id) => (path, data, status, op) =>
    request(path, data, status, op, id);
  request.setCreator = async (user, canCreate) => {
    const path = "/spaces/" + spaceId + "/members";
    const current = (
      await request(path + "?keyword=" + encodeURIComponent(user.name))
    ).items.find((x) => x.id === user.id);
    assert.ok(current);
    if (current.canCreate !== canCreate)
      await request(path + "/" + user.id, {
        action: "update",
        version: current.version,
        canCreate,
      });
    assert.equal(
      (
        await request(path + "?keyword=" + encodeURIComponent(user.name))
      ).items.find((x) => x.id === user.id).canCreate,
      canCreate,
    );
  };
  return request;
}
const owner = client();
const credentials = { name: "测试所有者", password };
if (process.argv[3] === "isolation") {
  await owner("/login", credentials);
  await checkIsolation(owner, actor, client);
  process.exit(0);
}
if (process.argv[3]?.startsWith("migration-")) {
  await owner("/login", credentials);
  await verifyMigrations(owner, client, password, process.argv[3], base);
  process.exit(0);
}
if (process.argv[3]?.startsWith("storage-admin-")) {
  await owner("/login", credentials);
  await verifyStorageAdmin(owner, client, password, process.argv[3]);
  process.exit(0);
}
if (process.argv[3]?.startsWith("storage-")) {
  await owner("/login", credentials);
  await verifyStorage(owner, process.argv[3]);
  process.exit(0);
}
if (["import-failure", "import-retry"].includes(process.argv[3])) {
  await owner("/login", credentials);
  await verifyImportRollback(owner, process.argv[3] === "import-retry");
  process.exit(0);
}
if (["audit-failure", "audit-retry"].includes(process.argv[3])) {
  await owner("/login", credentials);
  const operation = "530d2ae3-ae04-4f54-89b2-fd8e951f19aa";
  const data = { name: "审计失败回滚", visibility: "private", review: false };
  const retry = process.argv[3] === "audit-retry";
  const result = await owner("/books", data, retry ? 200 : 500, operation);
  if (retry) await owner("/books", data, 409, operation);
  else assert.equal(result.code, "internal_error");
  assert.equal(
    (await owner("/books")).filter((b) => b.name === data.name).length,
    retry ? 1 : 0,
  );
  await verifyCommentRollback(owner, retry);
  process.exit(0);
}
if (process.argv[3] === "restart") {
  await owner("/login", credentials);
  await verifyRestartedAsset(owner);
  await verifyTransfer(owner);
  await verifyRestartedShare(owner, client());
  await verifyRestartedComments(owner);
  const folders = await owner("/search/folders");
  assert.ok(
    folders.some(
      (f) =>
        f.name === "智能清单 🌱" &&
        f.text === 'mode:smart kind:doc "Vue 3" C++ -示例' &&
        f.bookId === "",
    ),
  );
  console.log("重建后个人智能文件夹与查询规则验证通过。");
  const book = (await owner("/books")).find((b) => b.name === "审核资料");
  assert.ok(book);
  const root = "/books/" + book.id + "/nodes";
  const doc = (await owner(root)).find(
    (n) => n.version === 3 && n.published === 3 && !n.deleted,
  );
  assert.ok(doc);
  assert.equal((await owner(root + "/" + doc.id)).body, "# 提交时的正文 🌱");
  console.log("重建后团队登录、成员文集与已发布文档验证通过。");
  process.exit(0);
}
assert.deepEqual(await owner("/session"), { setup: true, user: null });
await owner("/books", undefined, 401);
await owner("/setup", { ...credentials, code: "wrong" }, 403);
const initialized = await owner("/setup", { ...credentials, code });
assert.ok(initialized.admin);
await owner("/setup", { ...credentials, code }, 409);
await owner("/logout", {});
await owner("/books", undefined, 401);
await owner("/login", { ...credentials, password: "incorrect-12345" }, 401);
await owner("/login", credentials);
// 初始配置来自环境，版本 0 有效。没有凭据时只提供预览，有凭据但没有文件时拒绝空任务。
const storageBase = "/admin/storage/migrations";
const emptyPlan = await owner(storageBase + "/preview?source=mysql&target=cos");
assert.equal(emptyPlan.version, 0);
assert.equal(emptyPlan.totalFiles, 0);
assert.equal(emptyPlan.activeId, "");
const noFiles = await owner(
  storageBase,
  { source: "mysql", target: "cos", version: 0 },
  409,
);
assert.equal(
  noFiles.code,
  emptyPlan.configured ? "migration_empty" : "migration_unconfigured",
);
assert.deepEqual((await owner(storageBase)).items, []);
assert.equal(spaceId, "");
spaceId = (await owner("/spaces", { name: spaceName, allowShare: true })).id;
const { id } = await owner("/books", {
  name: "审核资料",
  visibility: "members",
  review: true,
  description: "仅指定成员",
});
const actors = { owner };
let version = 1;
for (const role of ["admin", "editor", "reader", "outsider"]) {
  const name = "账号-" + role;
  const temporary = password + "-tmp";
  await owner("/users", { name, password: temporary, canCreate: false });
  const session = client();
  const first = await session("/login", { name, password: temporary });
  assert.equal(first.mustChangePassword, true);
  await session("/books", undefined, 403);
  await session("/account/password", { currentPassword: temporary, password });
  assert.equal((await session("/spaces")).items.length, 1);
  const { code } = await owner("/spaces/" + spaceId + "/invites", {
    kind: "direct",
  });
  assert.equal(
    (await session("/space-invites/join", { code })).status,
    "active",
  );
  actors[role] = session;
  if (role !== "outsider")
    await owner("/books/" + id + "/members", {
      name,
      role,
      version: version++,
    });
}
actors.book = (await owner("/books")).find((b) => b.id === id);
// 按姓名字面匹配。总数和分页必须使用相同的授权与筛选范围。
const membership = "/books/" + id + "/members";
for (const [resource, expected] of [
  ["/users", 4],
  [membership, 3],
]) {
  const all = await owner(resource);
  assert.equal(all.length, expected + 1);
  const url =
    resource +
    "?keyword=" +
    encodeURIComponent(" 账号- ") +
    "&pageSize=2&page=";
  const first = await owner(url + 1),
    second = await owner(url + 2),
    past = await owner(url + 20);
  assert.equal(first.total, expected);
  assert.equal(first.pageSize, 2);
  assert.equal(second.page, 2);
  assert.deepEqual(
    [...first.items, ...second.items],
    all.filter((u) => u.name.includes("账号-")),
  );
  assert.deepEqual(past.items, []);
  assert.equal(past.total, expected);
  for (const keyword of ["%", "_"])
    assert.equal(
      (await owner(resource + "?keyword=" + encodeURIComponent(keyword))).total,
      0,
    );
  for (const invalid of ["page=0", "pageSize=101", "page=x"])
    await owner(resource + "?" + invalid, undefined, 400);
}
await actors.editor("/users?page=1", undefined, 403);
await actors.reader(membership + "?page=1", undefined, 403);
await actors.outsider(membership + "?page=1", undefined, 404);
console.log("团队账号与成员查询、授权范围、字面筛选及稳定分页通过。");
const duplicateMember = await owner(
  membership,
  { name: "账号-editor", role: "reader", version, expectNew: true },
  409,
);
assert.equal(duplicateMember.code, "member_exists");
assert.equal(
  (await owner(membership + "?keyword=editor")).items[0].role,
  "editor",
);
await checkAccounts(owner, actor, client);
await testBooks(actors);
await testDocuments(actors);
await testAssets(actors);
await testSearch(actors, client());
await testFolders(actors, client());
await testReplace(actors, client());
await testShares(actors, client(), base);
await testTransfers(actors, client());
await testComments(actors, client());
const seed = await owner("/books/example", {});
const root = "/books/" + seed.id + "/nodes";
const items = await owner(root);
assert.equal(items.filter((n) => n.kind === "doc").length, 6);
await actors.outsider(root, undefined, 404);
const doc = items.find((n) => n.kind === "doc");
const path = root + "/" + doc.id;
const concurrent = await Promise.all(
  ["甲", "乙"].map(async (body) => {
    try {
      return await owner(path, {
        action: "save",
        title: "并发保存",
        body,
        version: 1,
      });
    } catch (e) {
      if (e.actual === 409 && e.message.includes("version_conflict"))
        return "conflict";
      throw e;
    }
  }),
);
assert.equal(concurrent.filter((v) => v === "conflict").length, 1);
await owner(path, { action: "publish", version: 2 });
assert.equal((await owner(path)).published, 2);
assert.doesNotMatch(JSON.stringify(await owner("/demo")), /并发保存/);
console.log("初始化、退出失效、真实并发写入、示例副本隔离与直接发布验证通过。");
await checkSpaces(owner, actor);
