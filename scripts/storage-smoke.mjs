import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { verifyRestartedAsset } from "./assets-smoke.mjs";

const path = "/admin/storage";
const probe = path + "/test";
const initial = {
  driver: "cos",
  version: 0,
  source: "environment",
  bucket: "test-docs-1250000000",
  region: "ap-guangzhou",
  prefix: "yechuan",
  credentialsSet: true,
  hasSessionToken: true,
  locationLocked: true,
};
const local = { ...initial, driver: "mysql", version: 1, source: "admin" };
const cloud = {
  ...local,
  driver: "cos",
  version: 2,
  prefix: "yechuan/admin",
  hasSessionToken: false,
};
const candidate = {
  driver: "cos",
  version: 0,
  bucket: cloud.bucket,
  region: cloud.region,
  prefix: cloud.prefix,
  secretId: "rotated-id",
  secretKey: "rotated-key",
  sessionToken: "",
};

// 先检查脱敏，防止断言失败时把敏感字段写入 CI 日志。
export function checkStorageResponse(res, json) {
  assert.equal(res.headers.get("cache-control"), "no-store");
  assert.ok(
    !/"(secretId|secretKey|sessionToken)":|mock-(id|key|token|private)|rotated-(id|key)|deny-read|q-signature=|myqcloud\.com/i.test(
      JSON.stringify(json),
    ),
    "存储响应包含敏感字段或云服务原始错误",
  );
}

async function upload(owner, name) {
  const book = (await owner("/books")).find((b) => b.name === "双存储文集");
  const root = "/books/" + book.id;
  const { report } = await owner(root + "/import");
  const bytes = Buffer.from("切换后的文件内容");
  const { url } = await owner(
    root + "/nodes/" + report.items[0].id + "/assets",
    {
      name,
      data: bytes.toString("base64"),
    },
  );
  assert.deepEqual((await owner(url.slice(4))).bytes, bytes);
}

export async function verifyStorageAdmin(owner, client, password, mode) {
  if (mode === "storage-admin-switch") {
    const reader = client();
    const bookAdmin = client();
    await reader("/login", { name: "账号-reader", password });
    await bookAdmin("/login", { name: "账号-admin", password });
    for (const [user, status] of [
      [client(), 401],
      [reader, 403],
      [bookAdmin, 403],
    ]) {
      await user(path, undefined, status);
      await user(probe, candidate, status);
      await user(path, candidate, status);
    }
    assert.deepEqual(await owner(path), initial);
    await owner(path, { driver: "mysql" }, 400);
    await owner(path, { ...candidate, driver: "mysql" }, 400);
    await owner(probe, { ...candidate, secretKey: "" }, 400);
    await owner(path, { ...candidate, prefix: "../other" }, 400);
    for (const change of [
      { bucket: "other-1250000000" },
      { region: "ap-beijing" },
    ]) {
      const blocked = await owner(path, { ...candidate, ...change }, 409);
      assert.equal(blocked.code, "storage_location_locked");
    }
    const op = randomUUID();
    assert.deepEqual(await owner(probe, candidate, 200, op), { ok: true });
    assert.equal((await owner(probe, candidate, 409, op)).code, "duplicate");
    assert.deepEqual(await owner(path), initial);
    assert.deepEqual(await owner(path, { driver: "mysql", version: 0 }), local);
    const stale = await owner(path, { driver: "mysql", version: 0 }, 409);
    assert.equal(stale.code, "storage_conflict");
    assert.deepEqual(await owner(path), local);
    await verifyRestartedAsset(owner);
    await upload(owner, "后台本地写入.txt");
    return;
  }
  if (mode === "storage-admin-enable") {
    // Go 在重建前清空了环境中的 COS 密钥，只有数据库中保留的配置可用。
    assert.deepEqual(await owner(path), local);
    await verifyRestartedAsset(owner);
    const next = { ...candidate, version: local.version };
    const reuse = { ...next, secretId: "", secretKey: "" };
    assert.deepEqual(await owner(probe, reuse), { ok: true });
    const denied = { ...next, sessionToken: "deny-read" };
    assert.equal((await owner(probe, denied, 503)).code, "cos_read_failed");
    const op = randomUUID();
    assert.equal((await owner(path, denied, 503, op)).code, "cos_read_failed");
    assert.deepEqual(await owner(path), local);
    // 相同操作号可重试。换用长期密钥时，必须清除上一组临时令牌。
    assert.deepEqual(await owner(path, next, 200, op), cloud);
    assert.equal((await owner(path, next, 409, op)).code, "duplicate");
    await owner(path, { driver: "mysql", version: local.version }, 409);
    assert.deepEqual(await owner(path), cloud);
    await upload(owner, "后台云端写入.txt");
    return;
  }
  assert.equal(mode, "storage-admin-restart");
  assert.deepEqual(await owner(path), cloud);
  await verifyRestartedAsset(owner);
  await upload(owner, "后台重建写入.txt");
}
