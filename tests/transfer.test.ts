import assert from "node:assert/strict";
import { test } from "node:test";
import {
  ApiError,
  expectUser,
  getDownload,
  postForm,
} from "../apps/web/src/api.ts";
import {
  canExport,
  fileProblem,
  formatSize,
  importData,
  outline,
  validName,
  type MigrationItem,
} from "../apps/web/src/transfer/model.ts";

test("可导入 MrDoc 和 Markdown 文件，拒绝不支持的文件和超限包", () => {
  for (const name of ["使用手册.ZIP", "草稿.md", "文档.Markdown"]) {
    assert.equal(fileProblem({ name, size: 32 << 20 }), "");
  }
  assert.ok(fileProblem({ name: "导出.zip.exe", size: 5 }));
  assert.ok(fileProblem({ name: "导出.zip", size: 0 }));
  assert.ok(fileProblem({ name: "导出.zip", size: (32 << 20) + 1 }));
  assert.equal(formatSize(531), "531 B");
  assert.equal(formatSize(1536), "1.5 KiB");
  assert.equal(formatSize(32 << 20), "32 MiB");
  assert.equal(validName("  🌳" + "川".repeat(119) + " "), true);
  for (const invalid of ["\t", "标题\n换行", "a".repeat(121)])
    assert.equal(validName(invalid), false);
});

test("迁移预览保持目录顺序、父文档和同级改名后的原文件路径", () => {
  const entry = (
    title: string,
    parent: number,
    kind: MigrationItem["kind"] = "doc",
  ): MigrationItem => ({ title, path: title + ".md", kind, parent, id: "" });
  const result = outline([
    entry("指南", -1, "folder"),
    entry("安装", 0),
    entry("配置", 1),
    { ...entry("安装 (2)", 0), path: "安装-17.md" },
    entry("附录", -1),
  ]);
  assert.deepEqual(
    result.map((i) => i.title),
    ["指南", "附录"],
  );
  assert.equal(result[0].kind, "folder");
  const [first, second] = result[0].children;
  assert.equal(first.kind, "doc");
  assert.equal(first.children[0].title, "配置");
  assert.equal(second.title, "安装 (2)");
  assert.equal(second.path, "安装-17.md");
  assert.deepEqual(outline([]), []);
});

test("导出默认发布内容，编辑成员才能选择含草稿版本，回收站禁止导出", () => {
  for (const role of ["owner", "admin", "editor", "reader"] as const) {
    assert.ok(canExport({ role, deleted: false }, "published"));
    assert.equal(
      canExport({ role, deleted: false }, "latest"),
      role !== "reader",
    );
    assert.ok(!canExport({ role, deleted: true }, "published"));
    assert.ok(!canExport({ role, deleted: true }, "latest"));
  }
});

test("预览与确认上传同一原文件，操作号独立，令牌只随确认表单提交", async (t) => {
  const file = new File([new Uint8Array([0, 10, 255])], "团队知识库.zip");
  const signal = new AbortController().signal;
  const requests: Request[] = [];
  expectUser("owner");
  t.after(() => expectUser(""));
  t.mock.method(
    globalThis,
    "fetch",
    async (path: string, init: RequestInit) => {
      requests.push(new Request("https://local.test" + path, init));
      return Response.json({ ok: true });
    },
  );
  await postForm("/imports/preview", importData(file), signal);
  await postForm(
    "/imports/confirm",
    importData(file, { name: "  已修改书名 ", token: "temporary" }),
    signal,
  );
  assert.deepEqual(
    requests.map((r) => new URL(r.url).pathname),
    ["/api/imports/preview", "/api/imports/confirm"],
  );
  const operations = new Set<string>();
  for (const [i, request] of requests.entries()) {
    assert.equal(request.method, "POST");
    assert.equal(request.cache, "no-store");
    assert.equal(request.headers.get("x-expected-user"), "owner");
    const id = request.headers.get("x-operation-id");
    assert.ok(id);
    operations.add(id);
    assert.match(
      request.headers.get("content-type")!,
      /^multipart\/form-data; boundary=/,
    );
    assert.equal(new URL(request.url).search, "");
    const form = await request.formData();
    assert.deepEqual(
      Array.from(form.keys()),
      i === 0 ? ["file"] : ["file", "token", "name"],
    );
    const uploaded = form.get("file");
    assert.ok(uploaded instanceof File);
    assert.equal(uploaded.name, file.name);
    assert.deepEqual(await uploaded.arrayBuffer(), await file.arrayBuffer());
    if (i === 1) {
      assert.equal(form.get("token"), "temporary");
      assert.equal(form.get("name"), "已修改书名");
    }
  }
  assert.equal(operations.size, 2);
});

test("导出下载使用当前会话，保留文件名、二进制和拒绝错误", async (t) => {
  expectUser("reader");
  t.after(() => expectUser(""));
  const signal = new AbortController().signal;
  const disposition = "attachment; filename=book.zip";
  const bytes = new Uint8Array([80, 75, 0, 255]);
  t.mock.method(
    globalThis,
    "fetch",
    async (path: string, init: RequestInit) => {
      const request = new Request("https://local.test" + path, init);
      assert.equal(request.method, "GET");
      assert.equal(request.headers.get("x-expected-user"), "reader");
      assert.equal(request.cache, "no-store");
      if (path.endsWith("latest"))
        return Response.json(
          { code: "export_forbidden", message: "仅编辑者", requestId: "trace" },
          { status: 403 },
        );
      return new Response(bytes, {
        headers: { "Content-Disposition": disposition },
      });
    },
  );
  const file = await getDownload("/books/1/export?scope=published", signal);
  assert.deepEqual(new Uint8Array(await file.blob.arrayBuffer()), bytes);
  assert.equal(file.disposition, disposition);
  await assert.rejects(
    getDownload("/books/1/export?scope=latest", signal),
    (e: unknown) =>
      e instanceof ApiError &&
      e.status === 403 &&
      e.code === "export_forbidden" &&
      e.requestId === "trace",
  );
});
