import type { Anchor } from "./api";

// 浏览器 textarea 将 CRLF 显示成一个换行。接口按原文的 UTF-16 码元计数，不能归一化后直接提交。
export function sourceOffset(body: string, position: number) {
  let offset = position;
  for (
    let i = body.indexOf("\r\n");
    i >= 0 && i < offset;
    i = body.indexOf("\r\n", i + 2)
  )
    offset++;
  return offset;
}
export function fieldOffset(body: string, position: number) {
  return body.slice(0, position).replace(/\r\n/g, "\n").length;
}

function boundary(text: string, pos: number) {
  return (
    Number.isInteger(pos) &&
    pos >= 0 &&
    pos <= text.length &&
    !(
      pos > 0 &&
      /[\uD800-\uDBFF]/.test(text[pos - 1]) &&
      /[\uDC00-\uDFFF]/.test(text[pos] ?? "")
    )
  );
}
export function matchesAnchor(body: string, anchor: Anchor) {
  const { start, end, quote } = anchor;
  return (
    start < end &&
    boundary(body, start) &&
    boundary(body, end) &&
    end - start <= 1000 &&
    Array.from(quote).length <= 500 &&
    body.slice(start, end) === quote
  );
}
