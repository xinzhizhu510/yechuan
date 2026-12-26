import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { setTimeout as delay } from "node:timers/promises";

const bookName = "分享权限验收";
const png = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+n3S0AAAAASUVORK5CYII=",
  "base64",
);
const attachment = Buffer.from("测试附件 🌿");
const open = "/shared/open";
const status = "/shared/status";
const read = "/shared/read";

// 文件响应没有 JSON 包装。公开访问使用全新请求，不传工作台登录 Cookie。
async function guestRequest(base, action, body) {
  const res = await fetch(base + "/api/shared/" + action, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "X-Operation-Id": randomUUID(),
      Origin: base,
    },
    body: JSON.stringify(body),
    redirect: "error",
    signal: AbortSignal.timeout(15000),
  });
  assert.equal(res.headers.get("cache-control"), "no-store");
  return res;
}

async function file(base, action, body, expected, image = false) {
  const res = await guestRequest(base, action, body);
  if (typeof expected === "number") {
    assert.equal(res.status, expected, action);
    const err = await res.json();
    assert.ok(err.code);
    assert.equal(err.requestId, res.headers.get("x-request-id"));
    return;
  }
  assert.equal(res.status, 200, action);
  assert.match(
    res.headers.get("content-disposition"),
    image ? /^inline;/ : /^attachment;/,
  );
  assert.equal(res.headers.get("x-content-type-options"), "nosniff");
  if (image) assert.equal(res.headers.get("content-type"), "image/png");
  assert.deepEqual(Buffer.from(await res.arrayBuffer()), expected);
}

const visit = (session) => ({ accessToken: session.accessToken });
const doc = (session, nodeId) => ({ ...visit(session), nodeId });
const itemIds = (data) => data.items.map((item) => item.id).sort();

// 即使同一个人拥有两本文集，管理链接、访问记录和访客阅读范围也不能跨文集串用。
async function checkBookBoundary(owner, anonymous, rule, live, rolling) {
  const { id } = await owner("/books", {
    name: "分享边界验收",
    visibility: "private",
  });
  const book = "/books/" + id;
  const shares = book + "/shares";
  const { id: nodeId } = await owner(book + "/nodes", {
    kind: "doc",
    title: "另一本文集",
    body: "只通过本书链接访问",
  });
  await owner(book + "/nodes/" + nodeId, { action: "publish", version: 1 });
  await owner(shares + "/" + live.id + "/visits", undefined, 404);
  await owner(shares + "/" + live.id + "/revoke", {}, 404);
  await anonymous(read, doc(rolling, nodeId), 404);
  const link = await owner(shares, rule);
  const session = await anonymous(open, { token: link.token });
  await anonymous(read, doc(session, nodeId));
  await owner(book, { action: "delete", version: 1 });
  await anonymous(open, { token: link.token }, 404);
  await anonymous(status, visit(session), 404);
  await anonymous(read, doc(session, nodeId), 404);
}

async function checkVisitLimit(
  base,
  owner,
  anonymous,
  shares,
  id,
  token,
  nodeId,
) {
  // 两个访客同时争抢最后一个名额。两次请求都走真实服务端鉴权。
  const attempts = await Promise.all([
    guestRequest(base, "open", { token }),
    guestRequest(base, "open", { token }),
  ]);
  assert.deepEqual(attempts.map((res) => res.status).sort(), [200, 410]);
  const session = await attempts.find((r) => r.ok).json();
  const denied = await attempts.find((r) => !r.ok).json();
  assert.ok(denied.code && !denied.accessToken);
  await anonymous(open, { token }, 410);
  await anonymous(status, visit(session));
  await anonymous(read, doc(session, nodeId));
  const links = await owner(shares + "?page=1&pageSize=10");
  const link = links.items.find((x) => x.id === id);
  assert.equal(link.status, "exhausted");
  assert.equal(link.visits, 1);
  assert.ok(!link.token);
  const records = shares + "/" + id + "/visits?pageSize=1&page=";
  const first = await owner(records + 1);
  assert.equal(first.total, 1);
  assert.equal(first.items.length, 1);
  assert.equal(first.items[0].visitor, "匿名访客");
  assert.ok(Number.isFinite(Date.parse(first.items[0].createdAt)));
  assert.deepEqual((await owner(records + 2)).items, []);
}

export async function testShares(
  { owner, admin, editor, reader, outsider },
  anonymous,
  base,
) {
  const { id: bookId } = await owner("/books", {
    name: bookName,
    visibility: "members",
    review: false,
  });
  const book = "/books/" + bookId;
  const nodes = book + "/nodes";
  const shares = book + "/shares";
  let version = 1;
  async function grant(user, role) {
    const name = (await user("/session")).user.name;
    await owner(book + "/members", { name, role, version: version++ });
    return name;
  }
  await grant(admin, "admin");
  await grant(editor, "editor");
  const readerName = await grant(reader, "reader");
  const rule = {
    nodeId: "",
    mode: "public",
    password: "",
    memberNames: [],
    fixed: false,
    allowCopy: false,
    allowDownload: false,
    allowExport: false,
    expiresAt: null,
    maxVisits: 0,
  };
  await anonymous(shares, undefined, 401);
  await anonymous(shares, rule, 401);
  for (const actor of [editor, reader]) {
    await actor(shares, undefined, 403);
    await actor(shares, rule, 403);
  }
  await outsider(shares, undefined, 404);
  await owner(shares, rule, 400);
  const { id: folder } = await editor(nodes, {
    kind: "folder",
    title: "公开目录",
  });
  const { id: hidden } = await editor(nodes, {
    kind: "doc",
    title: "保密父文档",
    parentId: folder,
    body: "草稿内容",
  });
  const { id: nodeId } = await editor(nodes, {
    kind: "doc",
    title: "待发布",
    parentId: hidden,
  });
  const path = nodes + "/" + nodeId;
  for (const id of [hidden, folder])
    await owner(shares, { ...rule, nodeId: id }, 400);
  const upload = (name, buffer) =>
    editor(path + "/assets", { name, data: buffer.toString("base64") });
  const image = await upload("预览图.png", png);
  const text = await upload("验收.txt", attachment);
  const body = "![图](" + image.url + ")\n\n[附件](" + text.url + ")";
  const imageId = image.url.split("/").at(-1);
  const fileId = text.url.split("/").at(-1);
  const title = "公开手册";
  await editor(path, { action: "save", title, body, version: 1 });
  await editor(path, { action: "publish", version: 2 });
  await editor(path, {
    action: "save",
    title: "草稿标题",
    body: "草稿内容",
    version: 2,
  });
  const single = { ...rule, nodeId };
  for (const fields of [
    { nodeId: undefined },
    { nodeId: null },
    { mode: "password", password: "short" },
    { mode: "members", memberNames: [] },
    { mode: "members", memberNames: [(await outsider("/session")).user.name] },
    { maxVisits: -1 },
    { expiresAt: new Date(Date.now() - 60000).toISOString() },
    { version: 3 },
  ])
    await owner(shares, { ...single, ...fields }, 400);
  const op = randomUUID();
  const snapshot = {
    ...single,
    fixed: true,
    allowCopy: true,
    allowExport: true,
    allowDownload: true,
  };
  const confirmed = { ...snapshot, expectedPublished: 2 };
  const fixed = await owner(shares, confirmed, 200, op);
  assert.match(fixed.id, /^[a-f0-9]{32}$/);
  assert.ok(/^[a-f0-9]{64}$/.test(fixed.token));
  assert.equal((await owner(shares, confirmed, 409, op)).code, "duplicate");
  const current = await admin(shares, single);
  const locked = await owner(shares, { ...rule, fixed: true });
  const live = await owner(shares, rule);
  const first = await anonymous(open, { token: fixed.token });
  assert.ok(first.accessToken && first.accessToken !== fixed.token);
  assert.ok(first.single);
  assert.equal(first.bookName, "");
  assert.ok(!JSON.stringify(first).includes(bookName));
  await anonymous(open, { token: first.accessToken }, 404);
  await anonymous(read, { accessToken: fixed.token, nodeId }, 404);
  assert.deepEqual(itemIds(first), [nodeId]);
  assert.equal(first.items[0].parentId, "");
  assert.equal(first.items[0].title, title);
  assert.equal(first.items[0].version, 2);
  assert.ok(
    first.fixed && first.allowDownload && first.allowCopy && first.allowExport,
  );
  const entire = await anonymous(open, { token: locked.token });
  assert.equal(entire.bookName, bookName);
  assert.deepEqual(itemIds(entire), [folder, nodeId].sort());
  assert.equal(entire.items.find((x) => x.id === nodeId).parentId, folder);
  const original = await anonymous(read, doc(first, nodeId));
  assert.equal(original.version, 2);
  assert.equal(original.body, body);
  await anonymous(read, { ...doc(first, nodeId), version: 3 }, 409);
  await file(base, "export", { ...doc(first, nodeId), version: 3 }, 409);
  assert.ok(!JSON.stringify([entire, first, original]).includes(hidden));
  assert.ok(
    !/草稿标题|草稿内容|保密父文档/.test(
      JSON.stringify([entire, first, original]),
    ),
  );
  await anonymous(read, doc(entire, hidden), 404);
  const restricted = await anonymous(open, { token: current.token });
  assert.ok(
    !restricted.fixed &&
      !restricted.allowCopy &&
      !restricted.allowDownload &&
      !restricted.allowExport,
  );
  const asset = (session, assetId, id = nodeId) => ({
    ...doc(session, id),
    assetId,
  });
  await file(base, "asset", asset(restricted, imageId), png, true);
  await file(base, "asset", asset(restricted, fileId), 403);
  await file(base, "export", doc(restricted, nodeId), 403);
  await file(base, "asset", asset(first, fileId), attachment);
  await file(base, "export", doc(first, nodeId), Buffer.from(body));

  // 追加一个公开文档，再发布不含附件的新版本。固定、动态分享各自只授权自己的发布快照。
  const { id: later } = await editor(nodes, {
    kind: "doc",
    title: "后续发布",
    body: "独立发布版本",
  });
  const laterPath = nodes + "/" + later;
  await editor(laterPath, { action: "publish", version: 1 });
  await editor(path, { action: "publish", version: 3 });
  assert.equal((await owner(shares, confirmed, 409)).code, "share_changed");
  await anonymous(read, doc(first, later), 404);
  await anonymous(read, doc(entire, later), 404);
  await file(base, "export", doc(first, later), 404);
  assert.deepEqual(
    itemIds(await anonymous(status, visit(entire))),
    [folder, nodeId].sort(),
  );
  const rolling = await anonymous(open, { token: live.token });
  await checkBookBoundary(owner, anonymous, rule, live, rolling);
  assert.deepEqual(itemIds(rolling), [folder, nodeId, later].sort());
  assert.equal((await anonymous(read, doc(first, nodeId))).body, body);
  assert.equal((await anonymous(read, doc(entire, nodeId))).version, 2);
  assert.equal((await anonymous(read, doc(restricted, nodeId))).version, 3);
  await anonymous(read, { ...doc(restricted, nodeId), version: 2 }, 409);
  assert.equal((await anonymous(read, doc(rolling, nodeId))).version, 3);
  await file(base, "asset", asset(restricted, imageId), 404);
  await file(base, "asset", asset(first, imageId), png, true);
  await file(base, "asset", asset(rolling, imageId, later), 404);

  const password = randomUUID();
  const secret = await owner(shares, {
    ...single,
    mode: "password",
    password,
    maxVisits: 1,
  });
  assert.equal(
    (await anonymous(open, { token: secret.token }, 403)).code,
    "password_required",
  );
  assert.equal(
    (
      await anonymous(
        open,
        { token: secret.token, password: "wrong-password" },
        403,
      )
    ).code,
    "password_invalid",
  );
  await anonymous(open, { token: secret.token, password });
  await anonymous(open, { token: secret.token, password }, 410);
  const limited = await owner(shares, { ...single, maxVisits: 1 });
  await checkVisitLimit(
    base,
    owner,
    anonymous,
    shares,
    limited.id,
    limited.token,
    nodeId,
  );
  const target = await owner(shares, {
    ...single,
    mode: "members",
    memberNames: [readerName],
  });
  await anonymous(open, { token: target.token }, 401);
  await outsider(open, { token: target.token }, 403);
  await editor(open, { token: target.token }, 403);
  const member = await reader(open, { token: target.token });
  await reader(read, doc(member, nodeId));
  await anonymous(read, doc(member, nodeId), 401);
  await editor(read, doc(member, nodeId), 403);
  const visits = shares + "/" + target.id + "/visits";
  await reader(visits, undefined, 403);
  const log = await admin(visits + "?page=1&pageSize=10");
  assert.equal(log.total, 1);
  assert.equal(log.items[0].visitor, readerName);
  await grant(reader, "remove");
  await reader(open, { token: target.token }, 403);
  await reader(status, visit(member), 403);
  await reader(read, doc(member, nodeId), 403);

  const links = await admin(shares + "?page=1&pageSize=10");
  assert.equal(links.total, 7);
  assert.equal(links.items.length, links.total);
  assert.ok(!JSON.stringify(links).includes(password));
  const unavailable = links.items.find((x) => x.id === target.id);
  assert.equal(unavailable.status, "unavailable");
  assert.ok(!unavailable.token);
  const summary = links.items.find((x) => x.id === fixed.id);
  assert.equal(summary.version, 2);
  assert.equal(summary.title, title);
  assert.equal(summary.visits, 1);
  assert.ok(summary.token === fixed.token);
  const page = await owner(shares + "?page=2&pageSize=2");
  assert.equal(page.total, links.total);
  assert.deepEqual(
    page.items.map((x) => x.id),
    links.items.slice(2, 4).map((x) => x.id),
  );
  await owner(shares + "?page=0", undefined, 400);
  await owner(visits + "?pageSize=101", undefined, 400);
  const revoke = shares + "/" + live.id + "/revoke";
  await editor(revoke, {}, 403);
  await admin(revoke, {});
  await owner(revoke, {}, 409);
  await anonymous(open, { token: live.token }, 404);
  await anonymous(status, visit(rolling), 404);
  await anonymous(read, doc(rolling, nodeId), 404);
  const revoked = (await owner(shares)).items.find((x) => x.id === live.id);
  assert.equal(revoked.status, "revoked");
  assert.ok(!revoked.token);
  await grant(admin, "editor");
  await anonymous(open, { token: current.token }, 404);
  await anonymous(status, visit(restricted), 404);

  const expiry = Date.now() + 3000;
  const short = await owner(shares, {
    ...single,
    expiresAt: new Date(expiry).toISOString(),
  });
  const brief = await anonymous(open, { token: short.token });
  assert.ok(Date.parse(brief.expiresAt) <= expiry);
  await delay(Math.max(0, expiry + 200 - Date.now()));
  await anonymous(open, { token: short.token }, 404);
  await anonymous(read, doc(brief, nodeId), 404);
  assert.equal(
    (await owner(shares)).items.find((x) => x.id === short.id).status,
    "expired",
  );

  // 下线必须同时切断旧会话对 Markdown、图片和附件的读取。
  await owner(path, { action: "withdraw", version: 3 });
  await anonymous(open, { token: fixed.token }, 404);
  await anonymous(read, doc(first, nodeId), 404);
  await file(base, "asset", asset(first, imageId), 404);
  await file(base, "asset", asset(first, fileId), 404);
  await file(base, "export", doc(first, nodeId), 404);
  await anonymous(status, visit(entire), 404);
  const retained = await owner(shares, { ...snapshot, nodeId: later });
  await editor(laterPath, {
    action: "save",
    version: 1,
    title: "后续发布",
    body: "第二版",
  });
  await editor(laterPath, { action: "publish", version: 2 });
  await anonymous(open, { token: retained.token });
  await owner(book, { action: "archive", version: version++ });
  await owner(shares, { ...snapshot, nodeId: later }, 403);
  await owner(shares + "/" + secret.id + "/revoke", {});
  await owner(book, { action: "unarchive", version: version++ });
  console.log(
    "整本及单篇分享、固定及最新发布版、访问统计、并发限额、成员与密码、附件导出、撤销和下线验证通过。",
  );
}

export async function verifyRestartedShare(owner, anonymous) {
  const book = (await owner("/books")).find((b) => b.name === bookName);
  const links = await owner("/books/" + book.id + "/shares?page=1&pageSize=10");
  const fixed = links.items.find(
    (x) => x.title === "后续发布" && x.fixed && x.status === "active",
  );
  assert.ok(fixed);
  assert.equal(fixed.version, 1);
  assert.equal(fixed.visits, 1);
  const session = await anonymous(open, { token: fixed.token });
  assert.equal(
    (await anonymous(read, doc(session, fixed.nodeId))).body,
    "独立发布版本",
  );
  console.log("重建后分享链接、访问次数及固定发布版本验证通过。");
}
