import assert from "node:assert/strict";
import { test } from "node:test";
import {
  fieldOffset,
  matchesAnchor,
  sourceOffset,
} from "../apps/web/src/comments/anchor.ts";

test("评论定位换算原始换行，不把表情符号拆成两个选区", () => {
  const body = "标题\r\n📦 预计 3 天\r\n到货。";
  const text = body.replaceAll("\r\n", "\n");
  const start = sourceOffset(body, text.indexOf("预计"));
  const end = sourceOffset(body, text.indexOf("货"));
  assert.equal(fieldOffset(body, start), text.indexOf("预计"));
  assert.equal(fieldOffset(body, end), text.indexOf("货"));
  assert.ok(matchesAnchor(body, { start, end, quote: "预计 3 天\r\n到" }));
  assert.equal(
    matchesAnchor(body, { start, end, quote: "预计 3 天\n到" }),
    false,
  );
  const icon = body.indexOf("📦");
  assert.equal(
    matchesAnchor(body, { start: icon, end: icon + 1, quote: body[icon] }),
    false,
  );
  assert.equal(
    matchesAnchor(body, {
      start: icon + 1,
      end: icon + 2,
      quote: body[icon + 1],
    }),
    false,
  );
});
test("引文按完整 Unicode 字符限制长度，拒绝越界和不匹配的引文", () => {
  const body = "📦".repeat(501);
  assert.ok(
    matchesAnchor(body, { start: 0, end: 1000, quote: body.slice(0, 1000) }),
  );
  assert.equal(
    matchesAnchor(body, { start: 0, end: body.length, quote: body }),
    false,
  );
  assert.equal(
    matchesAnchor(body, { start: 1000, end: 1003, quote: "📦" }),
    false,
  );
  assert.equal(matchesAnchor(body, { start: 0, end: 2, quote: "页川" }), false);
});
