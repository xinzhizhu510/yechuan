import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { readFileSync } from "node:fs";

// 用真实接口响应核对页面依赖的字段，防止讨论和回复的结构悄悄偏离对接文档。
const {
  components: { schemas },
} = JSON.parse(
  readFileSync(
    new URL("../docs/comments.openapi.json", import.meta.url),
    "utf8",
  ),
);
function checkFields(schema, value) {
  assert.deepEqual(
    Object.keys(value).sort(),
    Object.keys(schemas[schema].properties).sort(),
    schema + " 响应字段与 OpenAPI 不一致",
  );
}

const bookName = "文档讨论验收";
const title = "讨论定位校验";
const body = "# 记录\n甲🌱乙\n第二段";
const anchor = {
  start: body.indexOf("🌱"),
  end: body.indexOf("乙") + 1,
  quote: "🌱乙",
};
const internal = {
  scope: "internal",
  documentVersion: 1,
  content: "内部意见",
  anchor,
};
const published = {
  scope: "published",
  documentVersion: 1,
  content: "发布版问题",
};
const recoveryText = "审计恢复后只写入一次";

async function checkHidden(user, thread) {
  await user(thread, undefined, 404);
  await user(thread + "/replies", undefined, 404);
  await user(thread + "/replies", { version: 1, content: "越权回复" }, 404);
  await user(thread + "/resolve", { version: 1 }, 404);
  await user(thread + "/reopen", { version: 1 }, 404);
}

async function checkDraft(editor, path) {
  for (const data of [
    { documentVersion: 1, content: "缺少讨论范围" },
    { ...internal, scope: "unknown" },
    { ...internal, documentVersion: 0 },
    { ...internal, content: "  \t  " },
    { ...internal, content: "文".repeat(2001) },
    { ...internal, authorId: "0".repeat(32) },
  ])
    await editor(path, data, 400);
  await editor(path, { ...internal, content: "a".repeat(64 << 10) }, 413);
  for (const bad of [
    { ...anchor, start: anchor.start + 1 },
    { ...anchor, end: anchor.start + 1 },
    { ...anchor, end: body.length + 1 },
    { ...anchor, start: anchor.end },
    { ...anchor, quote: "🌱甲" },
  ]) {
    const error = await editor(path, { ...internal, anchor: bad }, 400);
    assert.equal(error.code, "invalid_anchor");
  }
  const op = randomUUID();
  const thread = await editor(path, internal, 200, op);
  assert.equal((await editor(path, internal, 409, op)).code, "duplicate");
  checkFields("Thread", thread);
  checkFields("Anchor", thread.anchor);
  assert.deepEqual(thread.anchor, anchor);
  assert.equal(thread.version, 1);
  assert.equal(thread.replyCount, 0);
  assert.equal(thread.authorId, (await editor("/session")).user.id);
  assert.deepEqual(await editor(path + "/" + thread.id), thread);
  return thread;
}

async function checkReplies({ owner, admin, editor, reader }, thread, path) {
  const replies = path + "/replies";
  const retry = randomUUID();
  await editor(replies, { version: 1, content: " " }, 400, retry);
  const request = { version: 1, content: "  第一条\n回复 🌱  " };
  const first = await editor(replies, request, 200, retry);
  checkFields("ReplyResult", first);
  checkFields("Thread", first.thread);
  checkFields("Reply", first.reply);
  assert.equal(first.thread.version, 2);
  assert.equal(first.thread.replyCount, 1);
  assert.equal(first.reply.content, request.content.trim());
  assert.equal(first.reply.authorName, "账号-editor");
  assert.equal((await editor(replies, request, 409, retry)).code, "duplicate");

  // 两个有效会话同时以同一版本回复，冲突的一方不能写入明细或增加计数。
  const results = await Promise.all(
    [admin, reader].map(async (user, i) => {
      try {
        return await user(replies, { version: 2, content: "并发回复" + i });
      } catch (e) {
        if (e.actual === 409 && e.message.includes("comment_conflict"))
          return null;
        throw e;
      }
    }),
  );
  const successes = results.filter(Boolean);
  assert.equal(successes.length, 1);
  const [winner] = successes;
  assert.equal(winner.thread.version, 3);
  assert.equal(winner.thread.replyCount, 2);
  assert.deepEqual(await reader(path), winner.thread);
  for (const [page, items] of [
    [1, [first.reply]],
    [2, [winner.reply]],
    [3, []],
  ]) {
    assert.deepEqual(await reader(replies + "?pageSize=1&page=" + page), {
      items,
      page,
      pageSize: 1,
      total: 2,
    });
  }
  await owner(replies + "?page=0", undefined, 400);
  await owner(path + "/resolve", { version: 0 }, 400);
  assert.equal(
    (await admin(path + "/resolve", { version: 2 }, 409)).code,
    "comment_conflict",
  );
  const op = randomUUID();
  const resolved = await reader(path + "/resolve", { version: 3 }, 200, op);
  assert.equal(resolved.state, "resolved");
  assert.equal(resolved.version, 4);
  assert.equal(resolved.resolvedById, thread.authorId);
  assert.equal(resolved.resolvedByName, thread.authorName);
  assert.ok(Number.isFinite(Date.parse(resolved.resolvedAt)));
  assert.equal(
    (await reader(path + "/resolve", { version: 3 }, 409, op)).code,
    "duplicate",
  );
  assert.equal(
    (await editor(replies, { version: 4, content: "已关闭" }, 409)).code,
    "comment_state",
  );
  assert.equal(
    (await owner(path + "/resolve", { version: 4 }, 409)).code,
    "comment_state",
  );
  const reopened = await editor(path + "/reopen", { version: 4 });
  assert.equal(reopened.version, 5);
  assert.equal(reopened.state, "open");
  assert.equal(reopened.resolvedAt, null);
  assert.equal(reopened.resolvedByName, "");
  assert.equal(reopened.resolvedById, "");
  assert.equal(
    (await admin(path + "/reopen", { version: 5 }, 409)).code,
    "comment_state",
  );
  const last = await reader(replies, { version: 5, content: "已复核" });
  assert.equal(last.thread.version, 6);
  assert.equal(last.thread.replyCount, 3);
  return admin(path + "/resolve", { version: 6 });
}

export async function testComments(actors, guest) {
  const { owner, admin, editor, reader, outsider } = actors;
  const { id } = await owner("/books", {
    name: bookName,
    visibility: "members",
    review: true,
  });
  const root = "/books/" + id;
  let version = 1;
  const member = (name, role) =>
    owner(root + "/members", { name, role, version: version++ });
  for (const role of ["admin", "editor", "reader"])
    await member("账号-" + role, role);
  const nodes = root + "/nodes";
  const doc = await editor(nodes, { kind: "doc", title, body });
  const folder = await editor(nodes, {
    kind: "folder",
    title: "目录无法发起讨论",
  });
  const node = nodes + "/" + doc.id;
  const path = node + "/comments";
  await guest(path, undefined, 401);
  await guest(path, published, 401);
  await owner(nodes + "/" + folder.id + "/comments", undefined, 404);
  await reader(path, undefined, 404);
  await reader(path, published, 404);
  const hidden = await checkDraft(editor, path);
  const hiddenPath = path + "/" + hidden.id;
  await editor(hiddenPath + "/replies", {
    version: 1,
    content: "仅编辑者可见",
  });

  // 审核期间保存第二版草稿，发布版讨论仍只能锚定提交时的第一版。
  await editor(node, { action: "submit", version: 1 });
  await editor(node, {
    action: "save",
    version: 1,
    title,
    body: "# 第二版\n另一个段落",
  });
  await admin(node, { action: "approve", version: 1, targetVersion: 1 });
  await outsider(path, undefined, 404);
  await reader(path, internal, 403);
  await reader(path + "?scope=internal", undefined, 403);
  await checkHidden(reader, hiddenPath);
  assert.deepEqual(await reader(path), {
    items: [],
    total: 0,
    page: 1,
    pageSize: 20,
  });
  assert.equal((await editor(path, internal, 409)).code, "document_conflict");
  assert.equal(
    (await reader(path, { ...published, documentVersion: 2 }, 409)).code,
    "document_conflict",
  );
  const draft = await editor(path, {
    ...internal,
    documentVersion: 2,
    anchor: { start: 0, end: 5, quote: "# 第二版" },
  });
  const anchored = await reader(path, { ...published, anchor });
  assert.deepEqual(anchored.anchor, anchor);
  assert.equal(anchored.authorId, (await reader("/session")).user.id);
  assert.equal(anchored.authorName, "账号-reader");
  const other = await admin(path, published);
  assert.equal(other.anchor, null);
  const otherPath = path + "/" + other.id;
  await reader(otherPath + "/resolve", { version: 1 }, 403);
  await admin(otherPath + "/resolve", { version: 1 });
  await reader(otherPath + "/reopen", { version: 2 }, 403);
  const thread = path + "/" + anchored.id;
  await checkHidden(outsider, thread);
  const resolved = await checkReplies(actors, anchored, thread);
  assert.equal(resolved.version, 7);
  // 即使分享允许阅读当前发布版，也不能借访客凭据带出内部或团队成员的讨论。
  const link = await owner(root + "/shares", {
    mode: "public",
    nodeId: doc.id,
    fixed: true,
    expectedPublished: 1,
  });
  const { accessToken } = await guest("/shared/open", { token: link.token });
  const snapshot = await guest("/shared/read", { accessToken, nodeId: doc.id });
  assert.equal(snapshot.body, body);
  assert.doesNotMatch(
    JSON.stringify(snapshot),
    /内部意见|发布版问题|仅编辑者可见|并发回复|已复核|"(comments|threads|replies)":/,
  );
  await guest(thread, undefined, 401);
  await guest(
    thread + "/replies",
    { accessToken, version: 7, content: "访客" },
    401,
  );
  await owner(root + "/shares/" + link.id + "/revoke", {});
  const list = await editor(
    path + "?scope=published&state=resolved&documentVersion=1&pageSize=1",
  );
  assert.deepEqual(list, { items: [resolved], page: 1, pageSize: 1, total: 2 });
  checkFields("ThreadPage", list);
  checkFields("ReplyPage", await reader(thread + "/replies"));
  const past = await reader(path + "?page=3&pageSize=1");
  assert.deepEqual(past, { items: [], total: 2, page: 3, pageSize: 1 });
  assert.equal((await reader(path + "?state=open")).total, 0);
  assert.equal((await owner(path + "?scope=internal")).total, 2);
  assert.deepEqual((await owner(path + "?documentVersion=2")).items, [draft]);
  assert.equal((await reader(path + "?documentVersion=2")).total, 0);
  assert.equal((await owner(path)).total, 4);
  for (const q of [
    "page=0",
    "pageSize=101",
    "scope=other",
    "state=invalid",
    "documentVersion=0",
    "state=open&state=resolved",
  ]) {
    await owner(path + "?" + q, undefined, 400);
  }

  // 同一文集内也不能拿另一篇文章的讨论 ID 越权读写。复制文档不复制讨论。
  const clone = await editor(node, {
    action: "copy",
    version: 2,
    parentId: "",
  });
  const clonePath = nodes + "/" + clone.id + "/comments";
  assert.equal((await owner(clonePath)).total, 0);
  await checkHidden(owner, clonePath + "/" + anchored.id);
  const cross = "/books/" + actors.book.id + "/nodes";
  const sibling = (await owner(cross)).find(
    (n) => n.kind === "doc" && !n.deleted,
  );
  await owner(cross + "/" + doc.id + "/comments", undefined, 404);
  await checkHidden(
    owner,
    cross + "/" + sibling.id + "/comments/" + anchored.id,
  );

  await admin(node, { action: "withdraw", version: 2 });
  await reader(path, undefined, 404);
  await checkHidden(reader, thread);
  await editor(node, { action: "submit", version: 2 });
  await admin(node, { action: "approve", version: 2, targetVersion: 2 });
  assert.equal((await reader(path)).total, 0);
  await checkHidden(reader, thread);
  await checkHidden(reader, path + "/" + draft.id);
  assert.deepEqual(await editor(thread), resolved);
  const latest = await reader(path, {
    ...published,
    documentVersion: 2,
    content: "第二版待处理",
  });
  const latestPath = path + "/" + latest.id;
  await admin(node, { action: "delete", version: 2 });
  await owner(path, undefined, 404);
  await reader(latestPath, undefined, 404);
  await admin(node, { action: "restore", version: 2 });
  await owner(root, { action: "archive", version: version++ });
  assert.deepEqual(await reader(latestPath), latest);
  await owner(path, { ...published, documentVersion: 2 }, 403);
  await reader(latestPath + "/replies", { version: 1, content: "归档中" }, 403);
  await admin(latestPath + "/resolve", { version: 1 }, 403);
  await owner(root, { action: "unarchive", version: version++ });
  await member("账号-editor", "reader");
  await checkHidden(editor, hiddenPath);
  assert.deepEqual((await editor(path)).items, [latest]);
  await member("账号-reader", "remove");
  await reader(path, undefined, 404);
  await checkHidden(reader, latestPath);
  console.log(
    "文档讨论选区、版本隔离、并发回复、解决与重开、分页及撤权验证通过。",
  );
}

async function findComments(owner) {
  const book = (await owner("/books")).find((b) => b.name === bookName);
  const nodes = "/books/" + book.id + "/nodes";
  const doc = (await owner(nodes)).find(
    (n) => n.title === title && n.published === 2,
  );
  return nodes + "/" + doc.id + "/comments";
}

// 与文集测试复用同一轮审计故障，断言回复、计数、版本和操作号共同回滚。
export async function verifyCommentRollback(owner, retry) {
  const path = await findComments(owner);
  const latest = await owner(
    path + "?scope=published&state=open&documentVersion=2",
  );
  assert.equal(latest.total, 1);
  const thread = latest.items[0];
  assert.equal(thread.version, 1);
  const replies = path + "/" + thread.id + "/replies";
  const operation = "d1316516-1c4a-49bf-81ac-243071981b68";
  const input = { version: 1, content: recoveryText };
  const result = await owner(replies, input, retry ? 200 : 500, operation);
  if (retry)
    assert.equal(
      (await owner(replies, input, 409, operation)).code,
      "duplicate",
    );
  else assert.equal(result.code, "internal_error");
  const after = await owner(path + "/" + thread.id);
  assert.equal(after.version, retry ? 2 : 1);
  assert.equal(after.replyCount, retry ? 1 : 0);
  assert.equal((await owner(replies)).total, retry ? 1 : 0);
}

export async function verifyRestartedComments(owner) {
  const path = await findComments(owner);
  const { items, total } = await owner(path);
  assert.equal(total, 5);
  const first = items.find(
    (t) => t.scope === "internal" && t.documentVersion === 1,
  );
  assert.deepEqual(first.anchor, anchor);
  assert.equal(first.content, internal.content);
  const closed = items.find((t) => t.version === 7);
  assert.equal(closed.state, "resolved");
  assert.equal(closed.resolvedByName, "账号-admin");
  assert.equal(closed.replyCount, 3);
  const latest = items.find(
    (t) => t.scope === "published" && t.documentVersion === 2,
  );
  const replies = await owner(path + "/" + latest.id + "/replies");
  assert.equal(replies.total, 1);
  assert.equal(replies.items[0].content, recoveryText);
  console.log("重建后讨论定位、处理状态和回复持久化验证通过。");
}
