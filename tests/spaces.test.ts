import assert from "node:assert/strict";
import { test } from "node:test";
import {
  expectUser,
  get,
  post,
  postDownload,
  getDownload,
  postForm,
  type Book,
} from "../apps/web/src/api.ts";
import {
  preferred,
  sortedSpaces,
  scopeFor,
  parseInvite,
  inviteLink,
} from "../apps/web/src/spaces/model.ts";
import {
  bookSession,
  reconcileSessions,
  clearSessions,
} from "../apps/web/src/spaces/memory.ts";
import type { Directory, Space } from "../apps/web/src/spaces/api.ts";

function team(id: string, opts: Partial<Space> = {}): Space {
  return {
    id,
    personal: false,
    name: "同名团队",
    code: id,
    role: "member",
    status: "active",
    canCreate: false,
    allowShare: false,
    allowExport: true,
    pinned: false,
    isDefault: false,
    joinedAt: "",
    description: "",
    icon: "",
    defaultCreate: false,
    allowCodes: true,
    externalEnabled: false,
    restoreRequested: false,
    version: 1,
    ...opts,
  };
}
const home = team("home", {
  personal: true,
  role: "owner",
  name: "个人空间",
  canCreate: true,
});
const one = team("one", { isDefault: true }),
  two = team("two", { pinned: true }),
  removed = team("removed", { status: "suspended" });
const directory: Directory = {
  items: [removed, one, two, home],
  canCreateTeam: true,
  allowExternal: true,
  pending: 0,
};

test("个人空间固定第一，同名团队按编号区分，深链覆盖默认空间，失权回到个人空间", () => {
  assert.equal(preferred(directory, "two", "one").id, "two");
  assert.equal(preferred(directory, "", "two").id, "one");
  assert.equal(preferred(directory, "removed", "two").id, "home");
  assert.equal(preferred(directory, "unknown", "one").id, "home");
  const sorted = sortedSpaces([one, two, home], ["one", "two"]);
  assert.deepEqual(
    sorted.map((item) => item.id),
    ["home", "two", "one"],
  );
  assert.throws(() => preferred({ ...directory, items: [one] }, "", ""));
});
test("空间访问偏好按账号和空间分别记录，撤权清理标签，恢复权限不恢复旧缓存", () => {
  const book: Book = {
    id: "book",
    name: "文集",
    description: "",
    visibility: "members",
    review: false,
    role: "editor",
    archived: false,
    deleted: false,
    version: 1,
    group: "",
    pinned: false,
    starred: false,
    position: 0,
  };
  const scope = scopeFor("alice", "one"),
    other = scopeFor("alice", "two");
  bookSession(scope, book).ids.push("private");
  assert.deepEqual(bookSession(scope, book).ids, ["private"]);
  assert.deepEqual(bookSession(other, book).ids, []);
  assert.deepEqual(bookSession(scopeFor("bob", "one"), book).ids, []);
  reconcileSessions(scope, [{ ...book, role: "reader" }]);
  assert.deepEqual(bookSession(scope, book).ids, []);
  bookSession(scope, book).ids.push("private");
  reconcileSessions(scope, []);
  assert.deepEqual(bookSession(scope, book).ids, []);
  bookSession(scope, book).ids.push("private");
  clearSessions(scope);
  assert.deepEqual(bookSession(scope, book).ids, []);
  clearSessions();
});
test("邀请码只从合法凭据或邀请片段解析，普通分享链接不可加入", () => {
  const code = "bf".repeat(16);
  const link = inviteLink("https://example.test", "/", code);
  assert.equal(parseInvite(link), code);
  assert.equal(parseInvite(" " + code + " "), code);
  assert.equal(parseInvite(link.replace("#invite/", "#share/")), "");
  assert.equal(parseInvite(code + "?token=abc"), "");
  assert.equal(parseInvite("team-name"), "");
});
test("JSON、表单上传和下载绑定同一用户与空间，分享访问不携带空间标识", async (t) => {
  const seen: Headers[] = [];
  t.after(() => expectUser(""));
  t.mock.method(
    globalThis,
    "fetch",
    async (_: string, request: RequestInit) => {
      seen.push(new Headers(request.headers));
      return Response.json({ ok: true });
    },
  );
  const signal = new AbortController().signal;
  expectUser("alice", "team");
  await get("/books");
  await post("/books", { name: "文集" });
  await postForm("/imports", new FormData(), signal);
  await getDownload("/books/1/export", signal);
  await postDownload("/shared/asset", {}, signal);
  for (const headers of seen.slice(0, 4)) {
    assert.equal(headers.get("X-Expected-User"), "alice");
    assert.equal(headers.get("X-Space-Id"), "team");
  }
  assert.equal(seen[4].has("X-Space-Id"), false);
});
test("隔离会主动取消旧空间读取，并丢弃已返回但迟到的响应", async (t) => {
  let previous: AbortSignal | undefined;
  t.after(() => expectUser(""));
  t.mock.method(
    globalThis,
    "fetch",
    async (_: string, request: RequestInit) => {
      previous = request.signal ?? undefined;
      return Response.json([{ name: "旧空间文集" }]);
    },
  );
  expectUser("alice", "one");
  const sent = get("/books");
  expectUser("alice", "two");
  assert.ok(previous?.aborted);
  await assert.rejects(sent, { name: "AbortError" });
});
