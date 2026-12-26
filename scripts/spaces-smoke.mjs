import assert from "node:assert/strict";
import { randomBytes } from "node:crypto";

// 只在独立冒烟库内使用真实注册会话。团队管理员、平台管理员和受邀成员相互独立。
export async function checkSpaces(owner, actor) {
  const password = randomBytes(18).toString("hex");
  const create = (name) =>
    actor("/register", { name, password, nickname: name + "昵称" });
  const alice = await create("多团队所有者");
  const bob = await create("定向邀请者");
  const carol = await create("审批申请者");
  const name = "交接验收团队";
  const { id } = await alice("/spaces", { name });
  const team = alice.inSpace(id);
  const b = bob.inSpace(id);
  const c = carol.inSpace(id);
  const prefix = "/spaces/" + id;
  const admin = "/admin/spaces/" + id;
  const users = prefix + "/members";
  const invite = prefix + "/invites";
  const join = "/space-invites/join";
  const transfer = prefix + "/transfers";
  const member = async (who) =>
    (await team(users)).items.find((m) => m.id === who.user.id);
  const change = async (who, action, fields = {}) =>
    team(users + "/" + who.user.id, {
      action,
      version: (await member(who)).version,
      ...fields,
    });
  const state = async () =>
    (
      await owner("/admin/spaces?keyword=" + encodeURIComponent(name))
    ).items.find((s) => s.id === id);
  // 团队编号使用 ASCII，关键字仍需支持任意中文和表情，含零命中以及多团队分页。
  const unmatched = await owner(
    "/admin/spaces?keyword=" + encodeURIComponent("搜不到的团队🌱"),
  );
  assert.equal(unmatched.total, 0);
  assert.deepEqual(unmatched.items, []);
  await owner(users, undefined, 404);
  await alice("/admin/spaces", undefined, 403);
  await team(prefix + "/preference", { pinned: true, isDefault: true });
  assert.equal((await team("/spaces")).items[1].isDefault, true);
  await team(prefix + "/settings", { version: 1, description: "交接验收" });
  await team(prefix + "/settings", { version: 1, name: "不生效" }, 409);
  await team(invite, { kind: "direct", seats: 2 }, 400);
  const direct = await team(invite, { kind: "target", name: bob.user.name });
  const preview = await carol("/space-invites/preview", direct);
  assert.equal(preview.spaceId, id);
  assert.equal(preview.kind, "target");
  assert.ok(!JSON.stringify(preview).includes(bob.user.name));
  await carol(join, direct, 403);
  const invitation = (await bob("/space-invites")).items[0];
  assert.equal(invitation.id, preview.id);
  assert.equal((await bob(join, { inviteId: invitation.id })).status, "active");
  assert.equal((await bob(join, direct)).status, "active");
  await b(invite, { kind: "direct" }, 403);
  await b("/books", { name: "尚未授权", visibility: "private" }, 403);
  await change(bob, "update", { role: "admin" });
  await b(users + "/" + alice.user.id, { action: "suspend", version: 1 }, 403);
  await b(prefix + "/settings", { version: 2, allowShare: true }, 403);
  const review = await b(invite, { kind: "review", days: 1 });
  await carol(join, { ...review, reason: "申请加入" });
  await carol(join, review);
  const myRequest = (await carol("/space-requests")).items[0];
  assert.equal(myRequest.status, "pending");
  assert.equal((await b(prefix + "/requests")).total, 1);
  await carol("/space-requests/" + myRequest.id + "/withdraw", {});
  await b(prefix + "/requests/" + myRequest.id, { action: "approve" }, 409);
  await carol(join, review);
  const application = (await b(prefix + "/requests")).items[0];
  await b(prefix + "/requests/" + application.id, { action: "approve" });
  assert.equal((await c(users)).total, 3);
  assert.equal(
    (await b(invite)).items.find((i) => i.kind === "review").used,
    1,
  );
  await team(users + "/" + carol.user.id, {
    action: "update",
    canCreate: true,
    version: 1,
  });
  await team(
    users + "/" + carol.user.id,
    { action: "suspend", version: 1 },
    409,
  );
  const book = await c("/books", {
    name: "仅本人可见的交接清单",
    visibility: "private",
  });
  const path = "/books/" + book.id;
  await c(prefix + "/leave", {}, 409);
  assert.equal((await team(prefix + "/assets")).items[0].name, "");
  assert.equal(
    (await b(prefix + "/assets?keyword=" + encodeURIComponent("仅本人可见")))
      .total,
    0,
  );
  await b(path + "/nodes", undefined, 404);
  const offer = {
    kind: "books",
    books: [{ id: book.id, version: 1 }],
    targetId: bob.user.id,
  };
  await team(transfer, offer, 403);
  const stale = await c(transfer, offer);
  await c(path + "/nodes", {
    kind: "doc",
    title: "清单变化",
    body: "提出交接后的修改",
  });
  await b(transfer + "/" + stale.id, { action: "accept" }, 409);
  await c(transfer + "/" + stale.id, { action: "cancel" });
  await change(carol, "suspend");
  await c("/books", undefined, 404);
  assert.equal((await team(prefix + "/summary")).pendingBooks, 1);
  assert.deepEqual(await carol.inSpace("")("/books"), []);
  await change(carol, "resume");
  assert.equal((await c("/books")).length, 1);
  await change(carol, "remove");
  await c("/books", undefined, 404);
  const publicCode = await team(invite, { kind: "direct" });
  await carol(join, publicCode, 403);
  await b(
    transfer,
    { ...offer, targetId: alice.user.id, password, reason: "无权代管" },
    403,
  );
  await team(transfer, offer, 400);
  const forced = await team(transfer, {
    ...offer,
    password,
    reason: "已离开团队",
  });
  await b(transfer + "/" + forced.id, { action: "accept" });
  assert.equal((await b(path + "/nodes")).length, 1);
  assert.equal((await team(prefix + "/summary")).pendingBooks, 0);
  const back = await team(invite, { kind: "target", name: carol.user.name });
  await carol(join, back);
  assert.equal((await member(carol)).canCreate, false);
  assert.deepEqual(await c("/books"), []);
  const roleOffer = await team(transfer, {
    kind: "owner",
    password,
    targetId: carol.user.id,
  });
  await team(prefix + "/leave", {}, 409);
  await c(transfer + "/" + roleOffer.id, { action: "accept" });
  assert.equal((await member(carol)).role, "owner");
  await team(invite, { kind: "direct" }, 403);
  await team(prefix + "/leave", {});
  const stillValid = await c(invite, { kind: "direct" });
  await owner(admin, { action: "suspend", version: (await state()).version });
  await c("/books", undefined, 404);
  await owner(admin, { action: "resume", version: (await state()).version });
  await bob("/space-invites/preview", stillValid, 409);
  await c(prefix + "/lifecycle", { action: "dissolve", name, password });
  await b("/books", undefined, 404);
  await owner(
    admin,
    { action: "restore", version: (await state()).version },
    409,
  );
  await c(prefix + "/lifecycle", { action: "restore" });
  await owner(admin, { action: "restore", version: (await state()).version });
  assert.equal((await b(path + "/nodes")).length, 1);
  assert.equal(
    (await c(prefix + "/audit?action=space.transfer.accept")).total,
    2,
  );
  // 两个并发请求争用仅剩的一席，只允许一个成功。失败的用户不能进入该团队。
  const second = await alice("/spaces", { name: "并发名额" });
  const race = await alice("/spaces/" + second.id + "/invites", {
    kind: "direct",
  });
  const attempts = await Promise.allSettled([
    bob(join, race),
    carol(join, race),
  ]);
  assert.equal(attempts.filter((r) => r.status === "fulfilled").length, 1);
  const failure = attempts.find((r) => r.status === "rejected").reason;
  assert.equal(failure.actual, 409);
  assert.match(failure.message, /invite_unavailable/);
  assert.equal((await alice("/spaces/" + second.id + "/members")).total, 2);
  const adminSecond = "/admin/spaces/" + second.id;
  const nextOwner = attempts[0].status === "fulfilled" ? bob : carol;
  const reassign = {
    action: "replaceOwner",
    version: 1,
    targetName: nextOwner.user.name,
    reason: "平台核验完成",
  };
  await owner(adminSecond, reassign, 403);
  await owner("/users/" + alice.user.id + "/manage", {
    action: "disable",
    currentPassword: process.env.SMOKE_PASSWORD,
  });
  await alice("/spaces", undefined, 401);
  await owner(adminSecond, { ...reassign, reason: "" }, 400);
  await owner(adminSecond, { ...reassign, targetName: "非本团队账号" }, 404);
  await owner(adminSecond, reassign);
  assert.equal(
    (await nextOwner("/spaces")).items.find((s) => s.id === second.id).role,
    "owner",
  );
  assert.equal((await state()).id, id);
  console.log(
    "团队定向邀请、申请审批、并发名额、权限、交接、停用和解散恢复验证通过。",
  );
}
