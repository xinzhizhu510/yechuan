import { test } from "node:test";
import assert from "node:assert/strict";
import {
  ApiError,
  expectUser,
  get,
  post,
  postDownload,
} from "../apps/web/src/api.ts";

test("会话失效只影响发起请求的当前账号，保留服务端错误详情", async (t) => {
  const browser = new EventTarget();
  let ended = 0;
  browser.addEventListener("session-expired", () => ended++);
  Object.defineProperty(globalThis, "window", {
    value: browser,
    configurable: true,
  });
  t.after(() => {
    Reflect.deleteProperty(globalThis, "window");
    expectUser("");
  });
  const callers: string[] = [];
  t.mock.method(
    globalThis,
    "fetch",
    async (_: unknown, options: RequestInit) => {
      callers.push(new Headers(options.headers).get("X-Expected-User") ?? "");
      return Response.json(
        {
          code: "session_changed",
          message: "会话已失效",
          requestId: "request-test",
        },
        { status: 401 },
      );
    },
  );
  const denied = (e: unknown) =>
    e instanceof ApiError &&
    e.status === 401 &&
    e.code === "session_changed" &&
    e.requestId === "request-test";
  expectUser("earlier");
  const old = get("/books");
  expectUser("current");
  await assert.rejects(old, denied);
  await assert.rejects(post("/login"), denied);
  assert.equal(ended, 0);
  await assert.rejects(get("/books"), denied);
  assert.equal(ended, 1);
  assert.deepEqual(callers, ["earlier", "current", "current"]);
});

test("分享文件凭据留在请求体，下载保留二进制内容和错误信息", async (t) => {
  const data = { accessToken: "temporary", nodeId: "article" };
  const signal = new AbortController().signal;
  const disposition = 'attachment; filename="test.png"';
  let enabled = true;
  t.mock.method(globalThis, "fetch", async (url: string, init: RequestInit) => {
    assert.equal(url, "/api/shared/asset");
    assert.equal(init.method, "POST");
    assert.equal(init.cache, "no-store");
    assert.deepEqual(JSON.parse(String(init.body)), data);
    if (!enabled)
      return Response.json(
        { code: "share_denied", message: "无权下载", requestId: "blocked" },
        { status: 403 },
      );
    return new Response(new Uint8Array([0, 255, 10]), {
      headers: {
        "Content-Type": "image/png",
        "Content-Disposition": disposition,
      },
    });
  });
  const file = await postDownload("/shared/asset", data, signal);
  assert.equal(file.disposition, disposition);
  assert.equal(file.blob.type, "image/png");
  assert.deepEqual(
    Array.from(new Uint8Array(await file.blob.arrayBuffer())),
    [0, 255, 10],
  );
  enabled = false;
  await assert.rejects(
    postDownload("/shared/asset", data, signal),
    (e: unknown) =>
      e instanceof ApiError &&
      e.status === 403 &&
      e.code === "share_denied" &&
      e.requestId === "blocked",
  );
});
