import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";

const name = "编辑器附件授权";
const png = {
  name: "草图.png",
  data: "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+n3S0AAAAASUVORK5CYII=",
};
const unsafe = {
  name: "设计.svg",
  data: Buffer.from("<svg onload='alert(1)'/>").toString("base64"),
};
const api = (url) => {
  assert.match(url, /^\/api\/books\/[a-f0-9]{32}\/assets\/[a-f0-9]{32}$/);
  return url.slice(4);
};

async function readImage(user, path) {
  const { headers, bytes } = await user(path);
  assert.equal(headers.get("content-type"), "image/png");
  assert.equal(headers.get("cache-control"), "no-store");
  assert.match(headers.get("content-disposition"), /^inline;/);
  assert.deepEqual(bytes, Buffer.from(png.data, "base64"));
}

export async function testAssets({ owner, editor, reader, outsider, book }) {
  const { id } = await owner("/books", {
    name,
    visibility: "members",
    review: true,
  });
  const root = "/books/" + id;
  const nodes = root + "/nodes";
  let version = 1;
  const grant = async (user, role) =>
    owner(root + "/members", {
      name: (await user("/session")).user.name,
      role,
      version: version++,
    });
  await grant(reader, "reader");
  await grant(editor, "editor");
  const title = "图片及附件";
  const { id: node } = await editor(nodes, { title, kind: "doc" });
  const path = nodes + "/" + node;
  const upload = path + "/assets";
  const save = (version, body, status) =>
    editor(path, { action: "save", version, title, body }, status);
  const folder = await editor(nodes, { kind: "folder", title: "目录" });
  await editor(nodes + "/" + folder.id + "/assets", png, 404);
  await reader(upload, png, 403);
  await outsider(upload, png, 404);
  await editor(upload, { name: "bad", data: "?" }, 400);
  await editor(
    upload,
    {
      name: "过大.bin",
      data: Buffer.alloc(5 * 1024 * 1024 + 1).toString("base64"),
    },
    413,
  );
  const op = randomUUID();
  const image = await editor(upload, png, 200, op);
  assert.equal((await editor(upload, png, 409, op)).code, "duplicate");
  const file = await editor(upload, unsafe);
  assert.equal(image.image, true);
  assert.equal(file.image, false);
  assert.equal(file.name, unsafe.name);
  const img = api(image.url),
    attachment = api(file.url);
  await readImage(editor, img);
  await owner(img, undefined, 404);
  await reader(img, undefined, 404);
  await outsider(img, undefined, 404);
  // 用其他文集的路径拼接本文件 ID，或在其他文集的正文中伪造引用。
  await owner(img.replace(id, book.id), undefined, 404);
  for (const url of [image.url, image.url.replace(id, book.id)]) {
    await owner(
      "/books/" + book.id + "/nodes",
      { title, kind: "doc", body: "![图](" + url + ")" },
      400,
    );
  }
  const snapshot =
    "![草图](" + image.url + ")\n\n~~~md\n[仅示例](" + file.url + ")\n~~~";
  await save(1, snapshot);
  await readImage(owner, img);
  await editor(path, { action: "submit", version: 2 });
  await save(2, "[附件](" + file.url + ")");
  await owner(path, { action: "approve", version: 2, targetVersion: 2 });
  await readImage(reader, img);
  await reader(attachment, undefined, 404);
  await editor(path, { action: "submit", version: 3 });
  await owner(path, { action: "approve", version: 3, targetVersion: 3 });
  await reader(img, undefined, 404);
  const { headers, bytes } = await reader(attachment);
  assert.match(headers.get("content-disposition"), /^attachment;/);
  assert.equal(headers.get("content-type"), "application/octet-stream");
  assert.deepEqual(bytes, Buffer.from(unsafe.data, "base64"));
  await owner(path, { action: "withdraw", version: 3 });
  await reader(attachment, undefined, 404);
  await editor(path, { action: "revert", version: 3, targetVersion: 2 });
  const { id: copy } = await editor(path, {
    action: "copy",
    version: 4,
    parentId: "",
  });
  await owner(path, { action: "delete", version: 4 });
  await editor(upload, png, 404);
  await editor(attachment, undefined, 404);
  await readImage(owner, img);
  await reader(img, undefined, 404);
  const copied = nodes + "/" + copy;
  await editor(copied, { action: "submit", version: 1 });
  await owner(copied, { action: "approve", version: 1, targetVersion: 1 });
  await readImage(reader, img);
  await owner(copied, { action: "delete", version: 1 });
  await reader(img, undefined, 404);
  await editor(img, undefined, 404);
  await owner(copied, { action: "restore", version: 1 });
  await readImage(reader, img);
  await grant(reader, "remove");
  await reader(img, undefined, 404);
  console.log(
    "编辑器资源授权、上传去重、审核、还原、复制、下线及撤权验证通过。",
  );
}

export async function verifyRestartedAsset(owner) {
  const book = (await owner("/books")).find((b) => b.name === name);
  const nodes = "/books/" + book.id + "/nodes";
  const copied = (await owner(nodes)).find(
    (n) => !n.deleted && n.kind === "doc",
  );
  const { body } = await owner(nodes + "/" + copied.id);
  const match = body.match(/!\[草图\]\(([^)]+)\)/);
  assert.ok(match);
  await readImage(owner, api(match[1]));
  console.log("重建后图片内容及权限关联验证通过。");
}
