import assert from "node:assert/strict";
import { randomBytes } from "node:crypto";

function form(token = "") {
  const data = new FormData();
  data.set("file", new Blob(["# 空间独立导入"]), "独立.md");
  if (token) {
    data.set("token", token);
    data.set("name", "导入到错误团队");
  }
  return data;
}

// 在存储迁移固定计数用例结束后单独验证跨空间文件、外链和副本，使用真实注册会话。
export async function checkIsolation(owner, actor, client) {
  const password = randomBytes(18).toString("hex");
  const who = await actor("/register", { name: "隔离验证甲", password });
  const other = await actor("/register", { name: "隔离验证乙", password });
  const privateSpace = who.inSpace("");
  const alone = other.inSpace("");
  assert.equal((await privateSpace("/spaces")).items.length, 1);
  assert.deepEqual(await privateSpace("/books"), []);
  const a = (
    await privateSpace("/spaces", { name: "同名空间", allowShare: true })
  ).id;
  const b = (await privateSpace("/spaces", { name: "同名空间" })).id;
  const team = who.inSpace(a);
  const second = who.inSpace(b);
  const path = "/spaces/" + a;
  const initial = { name: "空间隔离", visibility: "private", review: false };
  await privateSpace("/books", { ...initial, visibility: "team" }, 400);
  const source = (await privateSpace("/books", initial)).id;
  const modern = "/books/" + source;
  const root = modern + "/nodes";
  const text = "竹海原件";
  const one = (
    await privateSpace(root, { kind: "doc", title: text, body: "正文" })
  ).id;
  const file = await privateSpace(root + "/" + one + "/assets", {
    name: "原件.txt",
    data: Buffer.from("原始附件").toString("base64"),
  });
  const draft = (
    await privateSpace(root, {
      kind: "doc",
      title: "私有草稿",
      body: "不能发布",
    })
  ).id;
  const body =
    "[原件](" +
    file.url +
    ") [本人](#book/" +
    source +
    "/" +
    one +
    ") [草稿](#book/" +
    source +
    "/" +
    draft +
    ")";
  await privateSpace(root + "/" + one, {
    action: "save",
    title: text,
    body,
    version: 1,
  });
  await privateSpace(root + "/" + one, { action: "publish", version: 2 });
  await privateSpace(
    modern,
    { action: "transfer", version: 1, name: other.user.name },
    403,
  );
  for (const wrong of [
    team,
    second,
    alone,
    owner.inSpace(""),
    owner.inSpace(a),
  ]) {
    await wrong(root, undefined, 404);
    await wrong(file.url.slice(4), undefined, 404);
    await wrong(modern + "/export", undefined, 404);
  }
  const folder = { name: "同名文件夹", text };
  for (const x of [privateSpace, team, second]) {
    assert.deepEqual(await x("/search/folders"), []);
    await x("/search/folders", folder);
    assert.equal((await x("/search/folders")).length, 1);
  }
  const terms = { find: text, replace: "越界", scope: "all" };
  const q = { ...terms, bookIds: [], page: 1, pageSize: 10 };
  const preview = await privateSpace("/search/replace/preview", q);
  assert.equal(preview.total, 1);
  assert.equal((await team("/search/replace/preview", q)).total, 0);
  const { bookId, nodeId, version, token } = preview.items[0];
  await team(
    "/search/replace/apply",
    { ...terms, bookId, nodeId, version, token, confirmed: true },
    404,
  );
  const upload = await privateSpace("/imports/preview", form());
  await team("/imports/confirm", form(upload.token), 409);
  assert.deepEqual(await team("/books"), []);
  const link = { mode: "public", nodeId: one };
  await privateSpace(modern + "/shares", link, 403);
  const settings = "/spaces/" + who.user.id + "/settings";
  await privateSpace(settings, { allowShare: true });
  const shared = await privateSpace(modern + "/shares", link);
  const guest = client().inSpace(b);
  const open = "/shared/open";
  await guest(open, { token: shared.token });
  await privateSpace(settings, { allowShare: false });
  await privateSpace(settings, { allowShare: true });
  await guest(open, { token: shared.token }, 404);
  const copy = modern + "/copy-to-space";
  const fields = { targetSpaceId: a, name: "副本", mode: "published" };
  const before = await privateSpace(copy, fields);
  assert.equal(before.documents, 1);
  assert.equal(before.attachments, 1);
  assert.equal(before.missingLinks, 1);
  await privateSpace(
    copy,
    { ...fields, targetSpaceId: b, token: before.token },
    409,
  );
  await privateSpace(root + "/" + one, {
    action: "save",
    title: text,
    body: body + " 新版本",
    version: 2,
  });
  await privateSpace(root + "/" + one, { action: "publish", version: 3 });
  await privateSpace(copy, { ...fields, token: before.token }, 409);
  const latest = await privateSpace(copy, { ...fields, mode: "latest" });
  assert.equal(latest.documents, 2);
  assert.equal(latest.missingLinks, 0);
  const estimate = await privateSpace(copy, fields);
  const confirm = {
    ...fields,
    token: estimate.token,
  };
  const copied = (await privateSpace(copy, confirm)).id;
  await privateSpace(copy, confirm, 409);
  assert.equal((await team("/books")).length, 1);
  assert.equal((await team(path + "/summary")).bytes, estimate.bytes);
  assert.deepEqual(await second("/books"), []);
  const dest = "/books/" + copied;
  await team(dest + "/copy-to-space", { ...fields, targetSpaceId: b }, 403);
  const items = await team(dest + "/nodes");
  assert.equal(items.length, 1);
  assert.equal(items[0].published, 0);
  const doc = await team(dest + "/nodes/" + items[0].id);
  assert.ok(doc.body.includes("#book/" + copied + "/" + items[0].id));
  assert.ok(!doc.body.includes(source));
  const url = doc.body.match(
    /\/api\/books\/[a-f0-9]{32}\/assets\/[a-f0-9]{32}/,
  )[0];
  assert.equal((await team(url.slice(4))).bytes.toString(), "原始附件");
  assert.equal((await privateSpace(root)).length, 2);
  await team(dest + "/nodes/" + items[0].id, { action: "publish", version: 1 });
  await team(dest, {
    action: "update",
    version: 1,
    name: "副本",
    visibility: "team",
  });
  const query = "/search?q=" + encodeURIComponent(text);
  assert.equal((await second(query)).total, 0);
  assert.equal((await team(query)).total, 1);
  await team(
    dest + "/members",
    { name: other.user.name, role: "editor", version: 2 },
    404,
  );
  await other.inSpace(a)("/books", undefined, 404);
  const invitation = await team(path + "/invites", { kind: "direct" });
  await alone("/space-invites/join", { code: invitation.code });
  const visitor = other.inSpace(a);
  assert.equal((await visitor(query)).total, 1);
  const recipient = await team(dest + "/shares", {
    nodeId: "",
    mode: "members",
    memberNames: [other.user.name],
  });
  await alone(open, { token: recipient.token });
  const change = async (canCreate) => {
    const member = (
      await team(
        path + "/members?keyword=" + encodeURIComponent(other.user.name),
      )
    ).items[0];
    await team(path + "/members/" + other.user.id, {
      action: "update",
      version: member.version,
      canCreate,
    });
  };
  await change(true);
  const own = (await alone("/books", initial)).id;
  const item = (
    await alone("/books/" + own + "/nodes", {
      kind: "doc",
      title: "测试",
      body: "授权撤销",
    })
  ).id;
  const tryCopy = "/books/" + own + "/copy-to-space";
  const options = { ...fields, mode: "latest" };
  const planned = await alone(tryCopy, options);
  await change(false);
  await alone(tryCopy, { ...options, token: planned.token }, 403);
  assert.equal(
    (await alone("/books/" + own + "/nodes/" + item)).body,
    "授权撤销",
  );
  assert.equal((await visitor("/books")).length, 1);
  await visitor(path + "/leave", {});
  await visitor("/books", undefined, 404);
  await visitor(dest + "/nodes", undefined, 404);
  await alone(open, { token: recipient.token }, 403);
  const profile = (
    await owner("/admin/spaces?keyword=" + encodeURIComponent("同名空间"))
  ).items.find((x) => x.id === a);
  await owner("/admin/spaces/" + a, {
    action: "quota",
    quota: profile.bytes + 1,
    version: profile.version,
  });
  await team(
    dest + "/nodes",
    { kind: "doc", title: "配额", body: "超出配额测试" },
    409,
  );
  assert.equal((await team(dest + "/nodes")).length, 1);
  console.log(
    "个人、双团队、分享撤权、预览绑定、文集与附件复制、用量回滚验证通过。",
  );
}
