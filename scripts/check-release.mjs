import { readFileSync, readdirSync } from "node:fs";
import assert from "node:assert/strict";
import { randomUUID, createHash } from "node:crypto";
const base = process.argv[2];
assert.match(base, /^http:\/\/127\.0\.0\.1:\d+$/);
const zip = readFileSync("output/release/yechuan-guide.zip");
// 固定必要插图的名称，逐一核对源文件与导入后的字节，防止漏图或用重复图片补足数量。
const expectedImages = [
  "ai-format.png",
  "assistant-review.png",
  "comments.png",
  "editor.png",
  "import.png",
  "members.png",
  "search.png",
  "share.png",
  "workspace.png",
];
assert.deepEqual(
  readdirSync("docs/guide/images")
    .filter((f) => f.endsWith(".png"))
    .sort(),
  expectedImages,
);
let cookie = "";
async function api(path, data) {
  const multipart = data instanceof FormData;
  const r = await fetch(base + "/api" + path, {
    method: data === undefined ? "GET" : "POST",
    body: multipart ? data : JSON.stringify(data),
    headers: {
      Cookie: cookie,
      Origin: base,
      "X-Operation-Id": randomUUID(),
      ...(multipart ? {} : { "Content-Type": "application/json" }),
    },
    redirect: "error",
    signal: AbortSignal.timeout(20000),
  });
  assert.equal(r.status, 200, "接口检查失败 " + path.split("/")[1]);
  if (path === "/setup") cookie = r.headers.get("set-cookie").split(";")[0];
  if (path.endsWith("/source") || path.includes("/assets/"))
    return Buffer.from(await r.arrayBuffer());
  return r.json();
}
assert.equal((await api("/session")).setup, true);
const code = readFileSync(0, "utf8").trim();
assert.match(code, /^[a-f0-9]{32}$/);
await api("/setup", {
  name: "guide-test",
  password: randomUUID(),
  code,
  registration: "closed",
});
function upload(token) {
  const form = new FormData();
  form.set("file", new Blob([zip]), "yechuan-guide.zip");
  if (token) {
    form.set("token", token);
    form.set("name", "页川使用手册");
  }
  return form;
}
const { token, report } = await api("/imports/preview", upload());
assert.equal(report.format, "yechuan");
assert.equal(report.documents, 15);
assert.equal(report.assets, expectedImages.length);
assert.deepEqual(report.issues, []);
const result = await api("/imports/confirm", upload(token));
const root = "/books/" + result.bookId;
const [mine] = await api("/books");
assert.equal(mine.visibility, "private");
const nodes = await api(root + "/nodes");
assert.equal(nodes.length, report.documents);
assert.ok(nodes.every((n) => !n.published && n.version === 1));
const checksum = (x) => createHash("sha256").update(x).digest("hex");
const images = new Set(
  expectedImages.map((f) => checksum(readFileSync("docs/guide/images/" + f))),
);
assert.equal(images.size, expectedImages.length);
const attached = new Set();
for (const node of nodes) {
  const doc = await api(root + "/nodes/" + node.id);
  assert.ok(doc.body.length > 150);
  for (const [link] of doc.body.matchAll(
    /\/api\/books\/[a-f0-9]{32}\/assets\/[a-f0-9]{32}/g,
  )) {
    if (!attached.has(link))
      assert.ok(images.delete(checksum(await api(link.slice(4)))));
    attached.add(link);
  }
  for (const [, bid, nid] of doc.body.matchAll(
    /#book\/([a-f0-9]{32})\/([a-f0-9]{32})/g,
  )) {
    assert.equal(bid, result.bookId);
    assert.ok(nodes.some((n) => n.id === nid));
  }
}
assert.equal(images.size, 0);
assert.equal(attached.size, expectedImages.length);
assert.equal(checksum(await api(root + "/import/source")), checksum(zip));
await api("/logout", {});
console.log(
  `预构建包验证完成，15 篇私有草稿、${expectedImages.length} 张插图、内链及原始 ZIP 通过核对。`,
);
