import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { setTimeout as wait } from "node:timers/promises";

const base = process.argv[2];
assert.match(base, /^http:\/\/127\.0\.0\.1:\d+$/);
const { YECHUAN_SETUP_CODE: code, SMOKE_PASSWORD: password } = process.env;
function account() {
  let cookie = "";
  const inSpace =
    (space = "") =>
    async (path, data, status = 200, options = {}) => {
      const res = await fetch(base + "/api" + path, {
        method: data === undefined ? "GET" : "POST",
        headers: {
          "Content-Type": "application/json",
          "X-Operation-Id": options.op ?? randomUUID(),
          "X-Space-Id": space,
          Origin: base,
          Cookie: cookie,
          Accept: options.stream ? "text/event-stream" : "application/json",
        },
        body: JSON.stringify(data),
        signal: options.signal ?? AbortSignal.timeout(10000),
        redirect: "error",
      });
      if (res.headers.has("set-cookie"))
        cookie = res.headers.get("set-cookie").split(";")[0];
      assert.equal(res.headers.get("cache-control"), "no-store");
      if (options.stream && res.status === 200) {
        assert.match(res.headers.get("content-type"), /^text\/event-stream/);
        return res;
      }
      const result = await res.json();
      assert.equal(
        res.status,
        status,
        path + " " + (result.code ?? "") + " " + (result.message ?? ""),
      );
      if (status >= 400)
        assert.equal(result.requestId, res.headers.get("x-request-id"));
      assert.ok(!JSON.stringify(result).includes("only-test-key-"));
      return result;
    };
  return Object.assign(inSpace(), { inSpace });
}
const me = account(),
  other = account(),
  device = account();
const credentials = { name: "测试写作", password };
await me("/setup", { ...credentials, code });
await device("/login", credentials);
await other("/register", { name: "另一作者", password });
const otherUser = (await other("/session")).user;

async function create(api, name, body, visibility = "private", review = false) {
  const bookId = (await api("/books", { name, visibility, review })).id;
  const root = "/books/" + bookId + "/nodes";
  const nodeId = (await api(root, { kind: "doc", title: name, body })).id;
  const doc = root + "/" + nodeId;
  return { bookId, nodeId, root, doc, path: doc + "/assist" };
}
async function preview(api, path, input) {
  const p = await api(path + "/preview", input);
  assert.ok(p.previewToken);
  return { input, previewToken: p.previewToken, confirmed: true };
}
async function propose(api, path, input, mode) {
  const { candidate, ticket } = await api(
    path + "/generate",
    await preview(api, path, input),
  );
  assert.ok(ticket);
  return { input, candidate, ticket, confirmed: true, mode };
}
const settings = (model) => ({
  version: 0,
  enabled: true,
  model,
  endpoint: "https://" + model + ".example.com/v1",
  apiKey: "only-test-key-" + model,
});
const local = await create(me, "基础排版", "# 开始\n正文");
const format = { action: "format", scope: "document", version: 1 };
const normalize = { ...format, action: "normalize" };
assert.equal((await me(local.path)).service.enabled, false);
await me(local.path + "/preview", format, 403);
const basic = await propose(me, local.path, normalize, "replace");
assert.equal((await me(local.path + "/apply", basic)).body, "# 开始\n\n正文");
const secretsOnly = await create(
  me,
  "配置脱敏",
  "```env\nPASSWORD=mask-test-secret-in-code\n```",
);
const cleaned = await propose(me, secretsOnly.path, normalize, "replace");
assert.equal(cleaned.candidate.body, "```env\nPASSWORD=*****\n```");
assert.equal((await me(secretsOnly.path + "/apply", cleaned)).version, 2);
assert.equal((await me("/ai/usage")).total, 0);
await other("/admin/ai/policy", undefined, 403);
await me("/admin/ai/policy", { version: 1, enabled: true, concurrency: 4 });
await me(
  "/ai/settings",
  { ...settings("personal"), endpoint: "http://127.0.0.1/v1" },
  400,
);
assert.equal(
  (await me("/ai/settings", settings("personal"))).keyConfigured,
  true,
);
assert.equal((await me("/ai/settings/test", { version: 1 })).success, true);
await me(
  "/ai/settings",
  { enabled: true, version: 1, endpoint: "https://other.example.com/v1" },
  400,
);
assert.equal((await other("/ai/settings")).keyConfigured, false);
{
  const body =
    "#部署手册\nAPI_KEY=sk-mask-test-secret-012345\n安装步骤\n1、备份\n2、检查\n\n```env\nPASSWORD=mask-test-secret-code\n```";
  const { doc, path } = await create(me, "自动脱敏", body);
  await me(doc, { action: "publish", version: 1 });
  const input = {
    ...format,
    instruction: "按默认排版 令牌：mask-test-secret-instruction",
  };
  const p = await me(path + "/preview", input);
  assert.equal(p.redactionCount, 2);
  assert.equal(p.instructionRedactionCount, 1);
  assert.equal(
    p.redactedSource,
    body
      .replace("sk-mask-test-secret-012345", "*****")
      .replace("mask-test-secret-code", "*****"),
  );
  assert.ok(!p.prompt.includes("PASSWORD="));
  assert.ok(!p.local && !JSON.stringify(p).includes("mask-test-secret"));
  assert.ok(Array.isArray(JSON.parse(p.prompt).source));
  const result = await me(path + "/generate", {
    input,
    previewToken: p.previewToken,
    confirmed: true,
  });
  assert.equal(result.redactionCount, 2);
  assert.ok(!JSON.stringify(result).includes("mask-test-secret"));
  const { candidate, ticket } = result;
  assert.equal(
    candidate.body,
    "# 部署手册\n\nAPI_KEY=*****\n\n## 安装步骤\n\n1. 备份\n2. 检查\n\n```env\nPASSWORD=*****\n```",
  );
  const apply = { input, candidate, ticket, mode: "replace", confirmed: true };
  await me(path + "/apply", { ...apply, candidate: { body } }, 409);
  assert.equal((await me(path + "/plan", apply)).body, candidate.body);
  assert.equal((await me(doc)).body, body);
  assert.equal((await me(path + "/apply", apply)).version, 2);
  const current = await me(doc);
  assert.equal(current.body, candidate.body);
  assert.equal(current.published, 1);
  const before = (await me("/ai/usage")).total;
  const block = await create(
    me,
    "只选代码",
    "```env\nAPI_KEY=mask-test-secret-code\n```",
  );
  assert.equal((await me(block.path + "/preview", format)).local, true);
  const masked = await propose(me, block.path, format, "replace");
  assert.equal(masked.candidate.body, "```env\nAPI_KEY=*****\n```");
  assert.equal((await me("/ai/usage")).total, before);
}
const source = await create(me, "参考", "只允许引用发布版本");
await me(source.doc, { action: "publish", version: 1 });
await me(source.doc, {
  action: "save",
  version: 1,
  title: "参考",
  body: "不应发送的新草稿",
});
const ref = {
  bookId: source.bookId,
  nodeId: source.nodeId,
  version: 1,
  source: "published",
};
const { bookId, path, doc } = await create(
  me,
  "操作指南",
  "部署流程\n启动服务",
  "private",
  false,
);
const file = await me(doc + "/assets", {
  name: "说明.txt",
  data: Buffer.from("附件内容").toString("base64"),
});
const original =
  "部署流程\n启动服务\n\n[附件](" + file.url + ")\n\n```sh\n不应发送\n```";
await me(doc, {
  action: "save",
  version: 1,
  title: "操作指南",
  body: original,
});
await me(doc, { action: "publish", version: 2 });
const layout = { ...format, version: 2 };
const p = await me(path + "/preview", layout);
assert.equal(p.service.model, "personal");
assert.ok(!p.prompt.includes(file.url) && !p.prompt.includes("不应发送"));
const request = {
  input: layout,
  previewToken: p.previewToken,
  confirmed: true,
};
await me(path + "/generate", { ...request, confirmed: false }, 400);
await me(
  path + "/generate",
  { ...request, input: { ...layout, instruction: "改了" } },
  409,
);
await device(path + "/generate", request, 409);
const op = randomUUID();
const res = await me(path + "/generate", request, 200, { stream: true, op });
const events = await res.text();
assert.match(events, /event: start/);
assert.match(events, /event: progress/);
const { candidate, ticket } = JSON.parse(
  events.split("event: done\ndata: ")[1],
);
assert.equal(
  candidate.body,
  original.replace("部署流程\n启动服务", "## 部署流程\n\n- 启动服务"),
);
await me(path + "/generate", request, 409, { op });
const apply = {
  input: layout,
  candidate,
  ticket,
  confirmed: true,
  mode: "replace",
};
await me(path + "/apply", { ...apply, candidate: { body: "改写了原文" } }, 409);
await me(path + "/apply", { ...apply, confirmed: false }, 400);
assert.equal((await me(path + "/plan", apply)).body, candidate.body);
assert.equal((await me(doc)).version, 2);
const saved = await me(path + "/apply", apply);
assert.equal(saved.version, 3);
assert.equal(saved.undoVersion, 2);
assert.equal((await me(doc)).published, 2);
await me(path + "/apply", apply, 409);
await me(doc, { action: "revert", version: 3, targetVersion: 2 });
assert.equal((await me(doc)).body, original);
const bad = await preview(me, path, {
  ...layout,
  version: 4,
  instruction: "无效排版",
});
await me(path + "/generate", bad, 422);
const brief = {
  action: "summary",
  version: 4,
  scope: "selection",
  range: { start: 0, end: 4 },
  references: [ref],
};
const confirmed = await preview(me, path, brief);
const summary = await propose(me, path, brief, "prepend");
await me("/books/" + source.bookId + "/ai-policy", {
  enabled: false,
  version: 0,
});
await me(path + "/generate", confirmed, 403);
await me(path + "/apply", summary, 403);
await me("/books/" + source.bookId + "/ai-policy", {
  enabled: true,
  version: 1,
});
await me(source.doc, { action: "withdraw", version: 2 });
await me(path + "/apply", summary, 404);

const topic = "页川知识管理";
const typed = {
  action: "generate",
  version: 4,
  topic,
  template: "manual",
  notes: "已有素材",
};
const generated = await propose(me, path, typed, "replaceAll");
await me(path + "/plan", generated, 400);
assert.equal(
  (
    await me(path + "/plan", {
      ...generated,
      overwrite: true,
      useTitle: true,
      useSummary: true,
    })
  ).body,
  "新导语\n\n## 新小节",
);
await propose(
  me,
  path,
  { ...typed, action: "outline", previous: "旧提纲", instruction: "分成两节" },
  "append",
);
const titles = await propose(
  me,
  path,
  { action: "titles", version: 4, scope: "document" },
  "title",
);
assert.equal(
  (await me(path + "/apply", { ...titles, titleIndex: 1 })).title,
  "第二种",
);
const rewrite = {
  action: "rewrite",
  version: 5,
  scope: "selection",
  range: { start: 0, end: 4 },
};
const chosen = await propose(me, path, rewrite, "replace");
const next = await propose(
  me,
  path,
  { action: "continue", version: 5, cursor: 4 },
  "insert",
);
assert.equal((await me(path + "/apply", next)).version, 6);
await me(path + "/apply", chosen, 409);

const teamID = (await me("/spaces", { name: "写作组" })).id;
const team = me.inSpace(teamID),
  author = other.inSpace(teamID);
const invitation = await me("/spaces/" + teamID + "/invites", {
  kind: "target",
  name: otherUser.name,
});
await other("/space-invites/join", { code: invitation.code });
const shared = await create(
  team,
  "团队文档",
  "部署流程\n启动服务",
  "team",
  true,
);
assert.equal((await team(shared.path)).service.enabled, false);
await me(shared.path + "/preview", format, 404);
await author(shared.path + "/preview", format, 403);
await author("/ai/settings", undefined, 403);
await team("/ai/settings", settings("group"));
await team("/books/" + shared.bookId + "/members", {
  name: otherUser.name,
  role: "editor",
  version: 1,
});
assert.equal((await author(shared.path)).service.model, "group");
const limited = await create(team, "私有来源", "不应发送");
const reference = {
  bookId: limited.bookId,
  nodeId: limited.nodeId,
  version: 1,
  source: "draft",
};
const all = { action: "summary", version: 1, scope: "document" };
await team(shared.path + "/preview", { ...all, references: [reference] }, 403);
await author(
  shared.path + "/preview",
  { ...all, references: [reference] },
  404,
);
await team(shared.path + "/preview", { ...all, references: [ref] }, 404);
await author(shared.doc, { action: "submit", version: 1 });
const fromEditor = await propose(author, shared.path, format, "replace");
await author(shared.path + "/apply", fromEditor);
assert.equal((await team(shared.doc)).pending, 1);
await team(shared.doc, { action: "approve", version: 2, targetVersion: 1 });
assert.equal((await team(shared.doc)).published, 1);
const slow = await preview(author, shared.path, {
  ...all,
  version: 2,
  instruction: "慢请求",
});
const url = shared.path + "/generate";
const pending = await author(url, slow, 200, { stream: true });
assert.equal((await author(url, slow, 429)).code, "ai_busy");
const policy = "/ai/members/" + otherUser.id;
await team(policy, { enabled: false, version: 0 });
const stream = await pending.text();
assert.ok(
  stream.includes("event: delta") &&
    stream.includes("event: error") &&
    !stream.includes("event: done"),
);
await team(policy, { enabled: true, version: 1 });
const current = await preview(author, shared.path, {
  ...all,
  version: 2,
  instruction: "慢请求",
});
const controller = new AbortController();
const cancelled = await author(url, current, 200, {
  stream: true,
  signal: controller.signal,
});
assert.ok((await cancelled.body.getReader().read()).value);
controller.abort();
for (let i = 0; i < 40; i++) {
  if (
    (await author("/ai/usage")).items.some((x) => x.status === "ai_cancelled")
  )
    break;
  await wait(50);
}
const usage = await team("/ai/usage?scope=space");
assert.ok(usage.items.some((x) => x.status === "ai_cancelled"));
assert.ok(
  usage.items.every((x) => x.spaceId === teamID && x.model === "group"),
);
assert.ok(!JSON.stringify(usage).includes("部署流程"));
await author("/ai/usage?scope=platform", undefined, 403);
await team("/ai/settings", {
  version: 1,
  enabled: true,
  dailyLimit: usage.today,
});
await author(url, current, 409);
const cap = await preview(author, shared.path, { ...all, version: 2 });
assert.equal((await author(url, cap, 429)).code, "ai_quota");
assert.equal((await team(shared.doc)).version, 2);
assert.ok((await me("/ai/usage")).items.every((x) => x.model === "personal"));
assert.ok((await me("/ai/usage?scope=platform")).total > usage.total);
