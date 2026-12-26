import { test } from "node:test";
import assert from "node:assert/strict";
import { displayDraft } from "../apps/web/src/ai/model.ts";
import type { Preview } from "../apps/web/src/ai/types.ts";

const prefix = "🌱 不动\r\n";
const line = "API_KEY=never-display";
const suffix = "\r\n保留后文";
const original = {
  id: "doc",
  version: 7,
  title: "测试",
  body: prefix + line + suffix,
};
const preview: Preview = {
  range: { start: prefix.length, end: prefix.length + line.length },
  local: true,
  service: { enabled: false, host: "", model: "", revision: "" },
  redactionCount: 1,
  instructionRedactionCount: 0,
  redactedSource: "API_KEY=*****",
  system: "",
  prompt: "",
  sourceBytes: line.length,
  previewToken: "test",
  expiresAt: 1,
};
test("排版对照沿用原稿 UTF-16 范围，隐藏命中值并保留原稿供撤销", () => {
  for (const local of [true, false]) {
    const safe = displayDraft(original, { ...preview, local });
    assert.equal(safe.body, prefix + "API_KEY=*****" + suffix);
    assert.equal(original.body, prefix + line + suffix);
  }
});
test("仅有排版要求命中时不改正文，命中原文但缺少显示数据时不回填原值", () => {
  assert.equal(
    displayDraft(original, {
      ...preview,
      redactionCount: 0,
      instructionRedactionCount: 1,
    }),
    original,
  );
  for (const partial of [
    { redactedSource: undefined },
    { range: undefined },
    { range: { start: -1, end: 10 } },
  ]) {
    assert.ok(
      !displayDraft(original, { ...preview, ...partial }).body.includes(
        "never-display",
      ),
    );
  }
});
