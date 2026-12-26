import assert from "node:assert/strict";
import { test } from "node:test";
import { render, type GuestRender } from "../apps/web/src/workspace.ts";
import {
  fileName,
  outline,
  type SharedItem,
} from "../apps/web/src/share/guest/model.ts";

const book = "a".repeat(32);
const allowed = "b".repeat(32);
const hidden = "c".repeat(32);
const file = "d".repeat(32);
const path = "/api/books/" + book + "/assets/" + file;
const guest = { documents: new Set([allowed]), allowDownload: false };
function html(body: string, visitor?: GuestRender) {
  return render(body, visitor)
    .blocks.map((block) => block.html)
    .join("");
}

test("访客图片交由分享接口加载，附件和文档引用遵循链接权限", () => {
  const body = [
    '![图"片](' + path + ")",
    "[附件](" + path + ")",
    "[可读](#book/" + book + "/" + allowed + ")",
    "[其它](#book/" + book + "/" + hidden + ")",
    "[标题](#heading-1)",
  ].join("\n\n");
  const normal = html(body);
  assert.ok(normal.includes('src="' + path + '"'));
  assert.ok(normal.includes('href="' + path + '"'));
  const restricted = html(body, guest);
  assert.doesNotMatch(restricted, /src=|data-guest-file|\/api\/books|#book\//);
  assert.ok(!restricted.includes(hidden));
  assert.ok(restricted.includes('data-guest-image="' + file + '"'));
  assert.ok(restricted.includes('alt="图&quot;片"'));
  assert.ok(restricted.includes('data-guest-doc="' + allowed + '"'));
  assert.ok(restricted.includes('data-guest-heading="heading-1"'));
  const enabled = html(body, { ...guest, allowDownload: true });
  assert.ok(enabled.includes('data-guest-file="' + file + '"'));
  assert.doesNotMatch(enabled, /href="\/api|src=/);
  assert.equal(html(body), normal);
});

test("访客正文阻止外部图片、嵌入 HTML 和工作台跳转", () => {
  const rendered = html(
    "![外部](https://example.org/image) <script>alert(1)</script> [站内](/api/books) [协议相对](//example.org/x) [搜索](#search) [链接](https://example.org/doc)",
    guest,
  );
  assert.doesNotMatch(rendered, /<script|<img|href="(?:\/|#)/);
  assert.equal(rendered.match(/href=/g)?.length, 1);
  assert.match(rendered, /href="https:\/\/example.org\/doc"/);
  assert.match(rendered, /rel="noopener noreferrer"/);
});

test("访客目录按同级顺序展平，兼容子文档先返回和单篇分享", () => {
  const item = (id: string, parentId = ""): SharedItem => ({
    id,
    parentId,
    title: id,
    version: 1,
    kind: "doc",
  });
  const items = [
    item("nested", "child"),
    item("root"),
    item("child", "root"),
    item("last"),
  ];
  assert.deepEqual(
    outline(items).map(({ item, depth }) => [item.id, depth]),
    [
      ["root", 0],
      ["child", 1],
      ["nested", 2],
      ["last", 0],
    ],
  );
  assert.deepEqual(outline([items[1]]), [{ item: items[1], depth: 0 }]);
});

test("下载采用中文文件名，过滤路径分隔符，编码错误时回退", () => {
  assert.equal(
    fileName("attachment; filename*=UTF-8''%E9%A1%B5%E5%B7%9D.md", "file"),
    "页川.md",
  );
  assert.equal(
    fileName('attachment; filename="a/b:c?.png"', "file"),
    "a_b_c_.png",
  );
  assert.equal(
    fileName("attachment; filename*=UTF-8''bad%xx", "备用.md"),
    "备用.md",
  );
});
