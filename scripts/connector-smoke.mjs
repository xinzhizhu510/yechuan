import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";

// 仅在 smoke.sh 的独立 MySQL 和 API 实例运行。通过真实登录签发每个测试令牌。
const base = process.argv[2];
const password = process.env.SMOKE_PASSWORD;
assert.match(base, /^http:\/\/127\.0\.0\.1:\d+$/);
assert.ok(password && process.env.YECHUAN_SETUP_CODE);
const secret = "test-only-" + randomUUID();
let cookie = "",
  token = "";
async function request(path, data, headers, status = 200) {
  const res = await fetch(base + path, {
    method: data === undefined ? "GET" : "POST",
    headers: { "Content-Type": "application/json", ...headers },
    body: JSON.stringify(data),
    redirect: "error",
    signal: AbortSignal.timeout(15000),
  });
  if (path === "/api/login" && res.ok)
    cookie = res.headers.get("set-cookie").split(";")[0];
  assert.equal(res.headers.get("cache-control"), "no-store");
  assert.equal(
    res.status,
    status,
    path + " 请求标识 " + res.headers.get("x-request-id"),
  );
  if (status === 202) return;
  const json = await res.json();
  const text = JSON.stringify(json);
  assert.ok(!text.includes(secret), "测试凭据进入 API 响应");
  assert.ok(!token || !text.includes(token), "已有密钥不应被回显");
  if (status >= 400)
    assert.equal(json.requestId, res.headers.get("x-request-id"));
  return json;
}
const browser =
  (space = "") =>
  (path, data, status) =>
    request(
      "/api" + path,
      data,
      {
        Cookie: cookie,
        Origin: base,
        "X-Operation-Id": randomUUID(),
        "X-Space-Id": space,
      },
      status,
    );
const me = browser();
const user = await me("/login", { name: "测试所有者", password });
assert.ok(user.admin && user.id);
const platform = "/connectors/platform/policy";
const { policy } = await me(platform);
assert.equal(policy.enabled, false);
assert.equal(policy.openApi, false);
await me(platform, {
  action: "save",
  policy: {
    ...policy,
    enabled: true,
    openApi: true,
    rate: 300,
    writeRate: 150,
  },
});

const { id: bookId } = await me("/books", {
  name: "外部工具验收",
  visibility: "private",
  review: false,
});
const root = "/books/" + bookId + "/nodes";
const { id: parentId } = await me(root, { title: "技术笔记", kind: "folder" });
const { id: outside } = await me(root, { title: "其他目录", kind: "folder" });
const { id: outsideDoc } = await me(root, {
  title: "不可见的库外内容",
  kind: "doc",
  body: "数据库时区",
  parentId: outside,
});
const personal = { spaceId: user.id, bookId, parentId };

// 同一连接授权个人目录与另一团队文集。验证项目映射、团队送审和单独撤权。
const { id: teamId } = await me("/spaces", { name: "外部助手策略验收" });
const team = browser(teamId);
const teamPolicy = "/connectors/team/policy";
const setting = await team(teamPolicy);
await team(teamPolicy, {
  action: "save",
  policy: { ...setting.policy, enabled: true },
});
const manual = await team("/books", {
  name: "集成手册",
  visibility: "team",
  review: true,
});
const shared = { spaceId: teamId, bookId: manual.id, parentId: "" };
const settings = {
  client: "Codex",
  name: "隔离验收设备",
  permissions: policy.permissions,
  scopes: [personal, shared],
  destination: personal,
  templateId: "issue",
  rules: [{ project: "manual", target: shared, templateId: "manual" }],
  smart: true,
};
const created = await me("/connectors", {
  action: "create",
  connection: settings,
  days: 7,
});
let connection = created.connection;
token = created.token;
assert.ok(token && connection.id && connection.status === "pending");
const auth = () => ({ Authorization: "Bearer " + token });
const ping = (status) =>
  request("/mcp", { jsonrpc: "2.0", method: "ping", id: 1 }, auth(), status);
const rpc = async (method, params = {}) => {
  const id = randomUUID();
  const result = await request(
    "/mcp",
    { jsonrpc: "2.0", id, method, params },
    {
      ...auth(),
      Accept: "application/json, text/event-stream",
    },
  );
  assert.equal(result.id, id);
  assert.equal(result.error, undefined, method);
  return result.result;
};
const call = async (tool, args = {}, failure = "") => {
  const result = await rpc("tools/call", {
    name: "yechuan_" + tool,
    arguments: args,
  });
  const data = result.structuredContent;
  assert.equal(
    result.isError,
    !!failure,
    tool + " " + (data.code ?? "") + " " + (data.message ?? ""),
  );
  if (failure) assert.equal(data.code, failure, tool);
  assert.deepEqual(JSON.parse(result.content[0].text), data);
  return data;
};
const current = async () =>
  (await me("/connectors")).connections.find((v) => v.id === connection.id);
const reviewPath = (result) => {
  assert.equal(result.state, "needs_confirmation");
  assert.ok(!result.body && !result.beforeBody);
  const url = new URL(result.url);
  assert.equal(url.origin, base);
  assert.match(url.hash, /^#account\/review\/[a-f0-9]{32}$/);
  return "/connectors/review/" + url.hash.split("/").pop();
};

await request(
  "/mcp",
  { jsonrpc: "2.0", id: 1, method: "ping" },
  { Cookie: cookie },
  401,
);
const initialized = await rpc("initialize", {
  protocolVersion: "2025-11-25",
  clientInfo: { name: "connector-smoke", version: "1.0" },
  capabilities: {},
});
assert.equal(initialized.serverInfo.name, "yechuan");
await request(
  "/mcp",
  { jsonrpc: "2.0", method: "notifications/initialized" },
  auth(),
  202,
);
const list = (await rpc("tools/list")).tools;
assert.ok(
  list.some(
    (t) =>
      t.name === "yechuan_save_record" && t.annotations.readOnlyHint === false,
  ),
);
assert.equal((await current()).status, "pending");
const context = (await call("get_context")).data;
assert.equal(context.destination.parentId, parentId);
assert.equal((await current()).status, "active");
assert.equal(
  (await call("get_context", { project: "manual" })).data.destination.spaceId,
  teamId,
);
assert.equal((await me(root)).length, 3, "验证动作不能创建文章");
assert.deepEqual(
  (await call("list_tree")).data.map((n) => n.id),
  [parentId],
);
await call("get_document", { nodeId: outsideDoc }, "node_not_found");
await call(
  "save_record",
  {
    ...personal,
    parentId: outside,
    title: "越界创建",
    body: "拒绝",
    operationId: randomUUID(),
  },
  "node_not_found",
);
await call(
  "upload_asset",
  {
    name: "secret.key",
    data: Buffer.from("test").toString("base64"),
    operationId: randomUUID(),
  },
  "sensitive_content",
);
const staged = await call("upload_asset", {
  name: "检查.txt",
  data: Buffer.from("测试日志").toString("base64"),
  operationId: randomUUID(),
});
const input = {
  title: "数据库时区",
  body: "PASSWORD=" + secret + "\n\n[检查](attachment:1)",
  assetIds: [staged.data.assetId],
  operationId: randomUUID(),
};
const article = await call("save_record", input);
const { nodeId } = article;
assert.equal(article.state, "saved");
assert.equal(article.redactions, 1);
assert.equal(article.version, 1);
assert.equal((await call("save_record", input)).nodeId, nodeId);
await call(
  "save_record",
  { ...input, title: "同号改写" },
  "operation_conflict",
);
const doc = root + "/" + nodeId;
const draft = await me(doc);
assert.equal(draft.parentId, parentId);
assert.equal(draft.published, 0);
assert.ok(
  draft.body.includes("PASSWORD=*****") &&
    draft.body.includes("/api/books/" + bookId + "/assets/"),
);
assert.equal(
  (
    await call("save_record", {
      title: input.title,
      body: "另一份记录",
      operationId: randomUUID(),
    })
  ).state,
  "needs_choice",
);
assert.equal((await me(root)).length, 4);
assert.deepEqual(
  (await call("search", { query: "shujuku" })).data.map((v) => v.nodeId),
  [nodeId],
);
assert.equal(
  (await call("find_similar", { query: input.title })).data[0].nodeId,
  nodeId,
);

const more = {
  nodeId,
  body: "回滚检查",
  version: 1,
  operationId: randomUUID(),
};
assert.equal((await call("append_document", more)).version, 2);
assert.equal(
  (await request("/api/open/v1/append_document", more, auth())).version,
  2,
);
await call(
  "append_document",
  { ...more, operationId: randomUUID() },
  "version_conflict",
);
assert.equal((await call("get_history", { nodeId })).data.length, 2);
const update = {
  nodeId,
  title: "数据库时区复核",
  body: "变更后的草稿",
  version: 2,
  operationId: randomUUID(),
};
const preview = reviewPath(await call("prepare_update", update));
assert.equal(reviewPath(await call("prepare_update", update)), preview);
assert.equal(
  reviewPath(await call("get_operation", { operationId: update.operationId })),
  preview,
);
const waiting = await me("/connectors/mine/events?pending=true");
assert.equal(waiting.total, 1);
assert.equal(waiting.items[0].id, preview.split("/").pop());
assert.ok(waiting.items[0].target.includes("数据库时区"));
assert.equal((await me(doc)).version, 2);
const comparison = await me(preview);
assert.ok(comparison.beforeBody.endsWith("回滚检查"));
assert.equal(comparison.body, update.body);
assert.equal(comparison.assets.length, 1);
assert.equal(comparison.assets[0].name, "检查.txt");
assert.equal(comparison.assets[0].added, false);
await me(preview + "/images/" + comparison.assets[0].id, undefined, 404);
assert.equal((await me(preview, { decision: "accept" })).version, 3);
await me(preview, { decision: "accept" }, 409);
assert.deepEqual(await me(preview), { outcome: "saved", version: 3 });
assert.equal(
  (await call("get_operation", { operationId: update.operationId })).state,
  "saved",
);

const publish = reviewPath(
  await call("prepare_publish", {
    nodeId,
    version: 3,
    operationId: randomUUID(),
  }),
);
assert.equal((await me(publish)).event.action, "publish");
assert.equal((await me(publish, { decision: "accept" })).state, "published");
assert.equal((await me(doc)).published, 3);
const stale = reviewPath(
  await call("prepare_update", {
    ...update,
    version: 3,
    operationId: randomUUID(),
    body: "不应覆盖后续改动",
  }),
);
await me(doc, {
  action: "save",
  title: update.title,
  version: 3,
  body: "另一成员的新稿",
});
await me(stale, { decision: "accept" }, 409);
const conflict = await me(stale);
assert.equal(conflict.latestVersion, 4);
assert.equal(conflict.beforeBody, "另一成员的新稿");
assert.equal(conflict.body, "不应覆盖后续改动");
assert.equal((await me(stale, { decision: "reject" })).state, "rejected");
assert.equal((await me(stale)).outcome, "rejected");
assert.equal((await me(doc)).body, "另一成员的新稿");
assert.equal((await me(doc)).published, 3);

const teamRecord = await call("save_record", {
  project: "manual",
  title: "审核记录",
  body: "团队第一稿",
  operationId: randomUUID(),
});
assert.equal(teamRecord.spaceId, teamId);
const submission = reviewPath(
  await call("prepare_publish", {
    project: "manual",
    nodeId: teamRecord.nodeId,
    version: 1,
    operationId: randomUUID(),
  }),
);
assert.equal((await me(submission)).event.action, "submit");
assert.equal((await me(submission, { decision: "accept" })).state, "submitted");
const submitted = await team(
  "/books/" + manual.id + "/nodes/" + teamRecord.nodeId,
);
assert.equal(submitted.pending, 1);
assert.equal(submitted.published, 0);
// 先产生待确认请求，再压低团队额度。外部直写和本人确认均须回滚。
const quotaPreview = reviewPath(
  await call("prepare_update", {
    nodeId: teamRecord.nodeId,
    project: "manual",
    title: "审核记录",
    body: "超过当前团队额度的编辑内容",
    version: 1,
    operationId: randomUUID(),
  }),
);
const teamInfo = (
  await me("/admin/spaces?keyword=" + encodeURIComponent("外部助手策略验收"))
).items.find((x) => x.id === teamId);
await me("/admin/spaces/" + teamId, {
  action: "quota",
  quota: teamInfo.bytes + 1,
  version: teamInfo.version,
});
await call(
  "save_record",
  {
    project: "manual",
    title: "不应写入的记录",
    body: "测试新增超额回滚",
    operationId: randomUUID(),
  },
  "space_quota",
);
assert.equal(
  (await me(quotaPreview, { decision: "accept" }, 409)).code,
  "space_quota",
);
assert.equal((await team("/books/" + manual.id + "/nodes")).length, 1);
assert.equal(
  (await team("/books/" + manual.id + "/nodes/" + teamRecord.nodeId)).version,
  1,
);
const grantPath =
  "/connectors/team/grants?page=1&pageSize=20&keyword=" +
  encodeURIComponent(settings.name);
const visibleGrants = await team(grantPath);
assert.equal(visibleGrants.total, 1);
assert.equal(visibleGrants.items[0].id, connection.id);
await team(teamPolicy, {
  action: "revoke",
  id: connection.id,
  version: connection.version,
});
assert.equal((await team(grantPath)).total, 0);
assert.equal((await me(quotaPreview)).outcome, "expired");
await call(
  "get_document",
  { project: "manual", nodeId: teamRecord.nodeId },
  "connector_forbidden",
);
assert.equal((await call("get_document", { nodeId })).version, 4);
const receipt = await call("get_operation", { operationId: input.operationId });
assert.equal(receipt.nodeId, nodeId);
assert.equal(receipt.state, "saved");
assert.equal(receipt.version, 1);
await me(doc, { action: "move", version: 4, parentId: outside });
await call("get_document", { nodeId }, "node_not_found");
await call(
  "get_operation",
  { operationId: input.operationId },
  "node_not_found",
);
assert.equal((await call("search", { query: "数据库" })).data.length, 0);

connection = await current();
assert.deepEqual(connection.scopes, [personal]);
const events = await me("/connectors/mine/events?pageSize=100");
assert.ok(
  events.items.some((e) => e.tool === "save_record" && e.state === "saved"),
);
assert.ok(!JSON.stringify(events).includes("另一成员的新稿"));
connection = (await me("/connectors", { action: "pause", connection }))
  .connection;
await ping(401);
await me("/connectors", { action: "resume", connection }, 400);
connection = (
  await me("/connectors", {
    action: "update",
    connection: { ...connection, rules: [] },
  })
).connection;
connection = (await me("/connectors", { action: "resume", connection }))
  .connection;
await ping(200);
const rotated = await me("/connectors", {
  action: "rotate",
  connection,
  days: 7,
});
await ping(401);
token = rotated.token;
await ping(200);
await me("/connectors", { action: "revoke", connection: rotated.connection });
await ping(401);
assert.equal(await current(), undefined);
console.log(
  "外部助手真实签发、MCP、开放 API、目录授权、草稿确认、发布送审及撤权验证通过。",
);
