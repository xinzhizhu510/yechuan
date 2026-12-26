import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { setTimeout as delay } from "node:timers/promises";
import { verifyRestartedAsset } from "./assets-smoke.mjs";
import { verifyTransfer } from "./transfer-smoke.mjs";

const path = "/admin/storage/migrations";
const download = { source: "cos", target: "mysql", version: 2 };
const upload = { source: "mysql", target: "cos", version: 2 };
const preview = ({ source, target }) =>
  path + "/preview?source=" + source + "&target=" + target;
const detail = ({ id }) => path + "/" + id;

async function plan(owner, direction, assets, imports, activeId = "") {
  const result = await owner(preview(direction));
  assert.ok(Number.isSafeInteger(result.totalBytes));
  assert.equal(result.totalBytes > 0, assets + imports > 0);
  assert.deepEqual(result, {
    ...direction,
    configured: true,
    activeId,
    assets,
    imports,
    totalFiles: assets + imports,
    totalBytes: result.totalBytes,
  });
  return result;
}

async function waitFor(owner, job, expected) {
  const deadline = Date.now() + 30000;
  for (let ms = 50; Date.now() < deadline; ms = Math.min(500, ms * 2)) {
    const next = await owner(detail(job));
    assert.equal(next.id, job.id);
    assert.equal(next.totalFiles, job.totalFiles);
    assert.equal(next.totalBytes, job.totalBytes);
    assert.equal(
      next.succeeded + next.failed + next.remaining,
      next.totalFiles,
    );
    assert.ok(next.succeeded >= job.succeeded && next.failed >= job.failed);
    assert.ok(
      next.movedBytes >= job.movedBytes && next.movedBytes <= job.totalBytes,
    );
    if (!["queued", "running", "cancelling"].includes(next.status)) {
      assert.equal(next.status, expected);
      assert.equal(next.remaining, 0);
      assert.ok(next.finishedAt);
      if (expected === "completed") {
        assert.equal(next.succeeded, next.totalFiles);
        assert.equal(next.failed, 0);
        assert.equal(next.movedBytes, next.totalBytes);
      }
      return next;
    }
    job = next;
    await delay(ms);
  }
  assert.fail("文件迁移等待超时，当前状态为 " + job.status);
}

async function queue(owner, client, password) {
  const cloud = await plan(owner, download, 13, 3);
  assert.ok(cloud.totalBytes > 8 << 20);
  await plan(owner, upload, 3, 1);
  await owner(preview(download) + "&source=mysql", undefined, 400);
  await owner(path + "?page=0&pageSize=20", undefined, 400);
  await owner(path + "/" + "0".repeat(32), undefined, 404);
  await owner(path, { ...download, target: "cos" }, 400);
  await owner(path, { source: "cos", target: "mysql" }, 400);
  assert.equal(
    (await owner(path, download, 400, "")).code,
    "missing_operation",
  );
  assert.equal(
    (await owner(path, { ...download, version: 1 }, 409)).code,
    "storage_conflict",
  );

  const op = randomUUID();
  const job = await owner(path, download, 200, op);
  assert.match(job.id, /^[a-f0-9]{32}$/);
  assert.equal(job.status, "queued");
  assert.equal(job.totalBytes, cloud.totalBytes);
  assert.equal((await owner(path, download, 409, op)).code, "duplicate");
  await plan(owner, upload, 3, 1, job.id);
  const conflicts = await Promise.all([
    owner(path, upload, 409),
    owner("/admin/storage", { driver: "mysql", version: 2 }, 409),
  ]);
  for (const result of conflicts) assert.equal(result.code, "migration_busy");

  const url = detail(job);
  for (const role of ["", "reader", "admin"]) {
    const user = client();
    if (role) await user("/login", { name: "账号-" + role, password });
    const status = role ? 403 : 401;
    await user(path, undefined, status);
    await user(preview(download), undefined, status);
    await user(path, download, status);
    await user(url, undefined, status);
    await user(url + "/failures", undefined, status);
    await user(url + "/retry", { version: 2 }, status);
    await user(url + "/cancel", {}, status);
  }
  const cancel = randomUUID();
  const stopped = await owner(url + "/cancel", {}, 200, cancel);
  assert.equal(stopped.status, "cancelled");
  assert.equal(stopped.remaining, cloud.totalFiles);
  assert.equal(stopped.movedBytes, 0);
  assert.equal(
    (await owner(url + "/cancel", {}, 409, cancel)).code,
    "duplicate",
  );
  await owner(url + "/cancel", {}, 409);
  await owner(url + "/retry", { version: 2 }, 409);

  // 测试进程将关闭当前服务，用同一个数据库和内存桶重新启动消费者。
  const pending = await owner(path, download);
  assert.equal(pending.status, "queued");
  assert.notEqual(pending.id, job.id);
  await plan(owner, download, 13, 3, pending.id);
  const history = await owner(path + "?page=2&pageSize=1");
  assert.deepEqual(history, {
    items: [stopped],
    total: 2,
    page: 2,
    pageSize: 1,
  });
}

// 在迁移前为审核通过的副本生成固定版本分享，后续重建只复用这条分享。
async function checkSharedImage(owner, guest, base, create) {
  const book = (await owner("/books")).find((b) => b.name === "编辑器附件授权");
  const root = "/books/" + book.id;
  const node = (await owner(root + "/nodes")).find(
    (n) => !n.deleted && n.kind === "doc",
  );
  assert.equal(node.published, 1);
  const shares = root + "/shares";
  if (create) {
    await owner(shares, {
      nodeId: node.id,
      mode: "public",
      fixed: true,
      expectedPublished: 1,
    });
  }
  const links = await owner(shares + "?page=1&pageSize=10");
  assert.equal(links.total, 1);
  const { accessToken } = await guest("/shared/open", {
    token: links.items[0].token,
  });
  const { body } = await guest("/shared/read", {
    accessToken,
    nodeId: node.id,
  });
  const image = body.match(/!\[草图\]\(\/api([^)]+)\)/)[1];
  const res = await fetch(base + "/api/shared/asset", {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Origin: base,
      "X-Operation-Id": randomUUID(),
    },
    body: JSON.stringify({
      accessToken,
      nodeId: node.id,
      assetId: image.split("/").at(-1),
    }),
    signal: AbortSignal.timeout(15000),
    redirect: "error",
  });
  assert.equal(res.status, 200);
  assert.equal(res.headers.get("cache-control"), "no-store");
  assert.equal(res.headers.get("content-type"), "image/png");
  assert.deepEqual(
    Buffer.from(await res.arrayBuffer()),
    (await owner(image)).bytes,
  );
  await guest(image, undefined, 401);
}

async function restore(owner) {
  const history = await owner(path);
  assert.equal(history.total, 2);
  assert.equal(history.pageSize, 20);
  const job = await waitFor(owner, history.items[0], "completed");
  assert.equal(job.source, "cos");
  assert.equal(job.totalFiles, 16);
  await plan(owner, download, 0, 0);
  await plan(owner, upload, 16, 4);
  assert.equal((await owner(path, download, 409)).code, "migration_empty");
  assert.deepEqual((await owner(detail(job) + "/failures")).items, []);
}

async function partial(owner) {
  const all = await plan(owner, upload, 16, 4);
  const job = await waitFor(owner, await owner(path, upload), "partial");
  assert.equal(job.succeeded, 16);
  assert.equal(job.failed, 4);
  assert.equal(job.totalBytes, all.totalBytes);
  const remaining = await plan(owner, upload, 0, 4);
  assert.equal(job.movedBytes, all.totalBytes - remaining.totalBytes);
  const failed = [];
  for (const page of [1, 2]) {
    const list = await owner(
      detail(job) + "/failures?page=" + page + "&pageSize=2",
    );
    assert.equal(list.total, 4);
    assert.equal(list.page, page);
    assert.equal(list.items.length, 2);
    for (const item of list.items) {
      assert.equal(item.kind, "imports");
      assert.match(item.recordId, /^[a-f0-9]{32}$/);
      assert.equal(item.code, "file_integrity");
      assert.ok(item.message);
      failed.push(item);
    }
  }
  assert.equal(new Set(failed.map((f) => f.recordId)).size, 4);
  assert.equal(
    failed.reduce((n, f) => n + f.sizeBytes, 0),
    remaining.totalBytes,
  );
}

async function retry(owner) {
  const previous = (await owner(path)).items.find(
    (job) => job.status === "partial",
  );
  const url = detail(previous) + "/retry";
  await owner(url, { version: 1 }, 409);
  const op = randomUUID();
  const retry = await owner(url, { version: 2 }, 200, op);
  assert.notEqual(retry.id, previous.id);
  assert.equal(retry.retryOf, previous.id);
  assert.equal(retry.totalFiles, previous.failed);
  assert.equal(retry.totalBytes, previous.totalBytes - previous.movedBytes);
  assert.equal((await owner(url, { version: 2 }, 409, op)).code, "duplicate");
  await waitFor(owner, retry, "completed");
  assert.deepEqual(await owner(detail(previous)), previous);
  assert.equal((await owner(url, { version: 2 }, 409)).code, "migration_empty");
  await plan(owner, upload, 0, 0);
  await plan(owner, download, 16, 4);
}

export async function verifyMigrations(owner, client, password, mode, base) {
  const setup = mode === "migration-queue";
  if (setup) await queue(owner, client, password);
  else if (mode === "migration-download") await restore(owner);
  else if (mode === "migration-partial") await partial(owner);
  else {
    assert.equal(mode, "migration-retry");
    await retry(owner);
  }
  const settings = await owner("/admin/storage");
  assert.equal(settings.driver, "cos");
  assert.equal(settings.version, 2);
  assert.equal(settings.locationLocked, mode !== "migration-download");
  await verifyRestartedAsset(owner);
  await checkSharedImage(owner, client(), base, setup);
  await verifyTransfer(owner);
}
