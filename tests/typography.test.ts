import { test } from "node:test";
import assert from "node:assert/strict";
import typography, {
  bodyLeading,
  codeType,
  markdownFontSize,
} from "../apps/web/src/typography.ts";

const { css } = typography.theme.extend.typography.DEFAULT;

test("正文按根字号和阅读比例缩放，默认预览与 100% 阅读相同", () => {
  assert.equal(css.fontSize, markdownFontSize(100));
  assert.equal(css.lineHeight, bodyLeading);
  assert.equal(bodyLeading, "1.65");
  for (const zoom of [80, 90, 100, 110, 150]) {
    const size = markdownFontSize(zoom);
    assert.ok(size.endsWith("rem"));
    assert.equal(parseFloat(size) * 16, (zoom * 15) / 100);
  }
});

test("阅读和即时编辑保持相同标题层级与代码字号，表格内代码不重复缩小", () => {
  for (const [i, expected] of [26, 21, 18, 16, 15, 14].entries()) {
    const level = i + 1;
    const style = Reflect.get(
      css,
      `h${level}, .cm-md-heading[aria-level="${level}"]`,
    );
    assert.equal(style.fontSize, expected / 15 + "em");
    assert.equal(style["--md-heading-size"], String(expected / 15));
  }
  assert.deepEqual(css.pre, codeType);
  assert.equal(codeType.fontSize, 13 / 15 + "em");
  assert.equal(css[":not(pre) > code"].fontSize, codeType.fontSize);
  assert.equal(css.table.fontSize, 14 / 15 + "em");
  assert.equal(css["table :not(pre) > code"].fontSize, 13 / 14 + "em");
});
