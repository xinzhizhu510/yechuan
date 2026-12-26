import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";

// 使用真实登录、注册、会话与受保护请求。仅在空库冒烟单独新建的账号上执行重置。
export async function checkAccounts(owner, actor, client) {
  const policy = "/admin/account-policy";
  const currentPassword = process.env.SMOKE_PASSWORD;
  const initial = await owner(policy);
  const { externalShares, ...settings } = initial;
  assert.equal(settings.registration, "open");
  assert.equal(externalShares, 0);
  const credentials = { name: "个人账号🌱", password: randomUUID() };
  const anonymous = client();
  await anonymous("/register", { ...credentials, admin: true }, 400);
  await anonymous(
    "/register",
    { ...credentials, password: "字".repeat(25) },
    400,
  );
  const user = await actor("/register", {
    ...credentials,
    nickname: "  私人用户  ",
  });
  assert.equal(user.user.nickname, "私人用户");
  assert.equal(user.user.admin, false);
  assert.equal(user.user.mustChangePassword, false);
  assert.ok(/^[a-f0-9]{32}$/.test(user.recoveryCode));
  await anonymous("/register", credentials, 409);
  await user(policy, undefined, 403);
  await user(policy, settings, 403);
  const mine = (await user("/spaces")).items;
  assert.equal(mine.length, 1);
  assert.equal(mine[0].personal, true);
  assert.equal(mine[0].id, user.user.id);
  assert.deepEqual(await user.inSpace("")("/books"), []);
  await user("/account/profile", { nickname: "一".repeat(33) }, 400);
  await user(
    "/account/profile",
    { nickname: "昵称", avatar: "https://invalid.example" },
    400,
  );
  await user(
    "/account/profile",
    { nickname: "昵称", avatar: "portrait-09" },
    400,
  );
  const legacy = await user("/account/profile", {
    nickname: "个人昵称",
    avatar: "🌙",
  });
  assert.equal(legacy.avatar, "portrait-03");
  assert.equal((await user("/session")).user.avatar, "portrait-03");
  const changed = await user("/account/profile", {
    nickname: "个人昵称",
    avatar: "portrait-08",
  });
  assert.equal(changed.nickname, "个人昵称");
  assert.equal(changed.avatar, "portrait-08");
  assert.equal((await user("/session")).user.avatar, "portrait-08");
  const accounts = await owner(
    "/users?keyword=" + encodeURIComponent(credentials.name),
  );
  assert.equal(
    accounts.items.find((u) => u.id === user.user.id)?.avatar,
    "portrait-08",
  );

  const additional = await actor("/login", credentials);
  assert.equal(additional.user.avatar, "portrait-08");
  const devices = await user("/account/devices");
  assert.equal(devices.length, 2);
  assert.equal(devices.filter((d) => d.current).length, 1);
  assert.ok(
    !/digest|password|token|recoveryCode/i.test(JSON.stringify(devices)),
  );
  await user("/account/devices", { id: devices.find((d) => !d.current).id });
  await additional("/spaces", undefined, 401);
  assert.equal((await user("/account/devices")).length, 1);
  await user("/account/recovery", { currentPassword: randomUUID() }, 400);
  const rotated = await user("/account/recovery", {
    currentPassword: credentials.password,
  });
  const reset = { name: credentials.name, password: randomUUID() };
  await anonymous(
    "/recover",
    { ...reset, recoveryCode: user.recoveryCode },
    400,
  );
  await anonymous("/recover", { ...reset, recoveryCode: rotated.recoveryCode });
  await user("/spaces", undefined, 401);
  await anonymous(
    "/recover",
    { ...reset, recoveryCode: rotated.recoveryCode },
    400,
  );
  const restored = await actor("/login", reset);
  assert.equal(restored.user.nickname, "个人昵称");
  const adminPath = "/users/" + restored.user.id + "/manage";
  await restored(
    adminPath,
    { action: "disable", currentPassword: reset.password },
    403,
  );
  await owner(
    "/users/" + (await owner("/session")).user.id + "/manage",
    { action: "disable", currentPassword },
    403,
  );
  await owner(
    adminPath,
    { action: "disable", currentPassword: randomUUID() },
    400,
  );
  await owner(adminPath, { action: "disable", currentPassword });
  await restored("/spaces", undefined, 401);
  await anonymous("/login", reset, 401);
  await owner(adminPath, { action: "enable", currentPassword });
  await restored("/spaces", undefined, 401);
  const temporary = randomUUID();
  await owner(adminPath, {
    action: "reset",
    currentPassword,
    password: temporary,
  });
  const temp = await actor("/login", { name: reset.name, password: temporary });
  assert.equal(temp.user.mustChangePassword, true);
  await temp("/spaces", undefined, 403);
  await temp("/account/recovery", { currentPassword: temporary }, 403);
  await temp(
    "/account/password",
    { currentPassword: temporary, password: temporary },
    400,
  );
  await temp("/account/password", {
    currentPassword: temporary,
    password: randomUUID(),
  });
  assert.equal((await temp("/session")).user.mustChangePassword, false);

  const controlled = await owner(policy, {
    ...settings,
    registration: "closed",
    allowExternal: false,
    allowTeams: false,
  });
  assert.equal((await temp("/spaces")).canCreateTeam, false);
  await temp("/spaces", { name: "不应被创建" }, 403);
  await owner(policy, settings, 409);
  const guest = { name: "仅邀请注册", password: randomUUID() };
  await anonymous("/register", guest, 403);
  const invited = await owner(policy, {
    ...settings,
    version: controlled.version,
    registration: "invite",
    defaultCanCreate: false,
  });
  await anonymous("/register", guest, 403);
  const space = await owner("/spaces", { name: "注册策略验证" });
  const { code } = await owner("/spaces/" + space.id + "/invites", {
    kind: "direct",
  });
  const invitee = await actor("/register", { ...guest, inviteCode: code });
  assert.equal((await invitee("/spaces")).items.length, 1);
  assert.equal(invitee.user.canCreate, false);
  assert.equal(
    (await invitee("/space-invites/join", { code })).status,
    "active",
  );
  assert.equal((await invitee("/spaces")).items.length, 2);
  await owner(policy, { ...settings, version: invited.version });
  assert.equal((await anonymous("/session")).registration, "open");
  console.log(
    "自助注册、身份隔离、密码恢复、设备撤销、账号停用、临时密码与平台注册策略通过。",
  );
}
