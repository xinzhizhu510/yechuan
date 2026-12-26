import { render, type Content } from "@/workspace";
import type { Draft } from "./types";

export type DraftText = Pick<Draft, "title" | "body">;

export function renderDraftPreview(body: string, scope: string): Content {
  // 沿用正文的转义及代码高亮。受限渲染不生成图片 src，候选稿也不提供跳转和下载入口。
  const content = render(
    body,
    { documents: new Set<string>(), allowDownload: false },
    scope,
  );
  const template = document.createElement("template");
  for (const block of content.blocks) {
    if (!/<(?:a|img)\b/.test(block.html)) continue;
    template.innerHTML = block.html;
    for (const image of template.content.querySelectorAll("img"))
      image.replaceWith("〔" + (image.alt || "图片") + "〕");
    for (const link of template.content.querySelectorAll("a"))
      link.replaceWith(...link.childNodes);
    block.html = template.innerHTML;
  }
  content.html = content.blocks.map((block) => block.html).join("");
  return content;
}

// 切片不能把一个代理对或 CRLF 拆到两段。
function splitAt(text: string, offset: number) {
  return /[\uDC00-\uDFFF]/.test(text.charAt(offset)) ||
    (text[offset - 1] === "\r" && text[offset] === "\n")
    ? offset - 1
    : offset;
}

export function sourcePages(text: string) {
  const pages: string[] = [];
  for (let from = 0; from < text.length;) {
    const end = splitAt(text, Math.min(from + 16384, text.length));
    pages.push(text.slice(from, end));
    from = end;
  }
  return pages;
}

function comparison(left: string, right: string, oldLine = 0, newLine = 0) {
  let start = 0;
  let commonEnd = 0;
  const limit = Math.min(left.length, right.length);
  while (start < limit && left[start] === right[start]) start++;
  start = Math.min(splitAt(left, start), splitAt(right, start));
  while (
    commonEnd < limit - start &&
    left.at(-1 - commonEnd) === right.at(-1 - commonEnd)
  )
    commonEnd++;
  if (
    commonEnd &&
    (splitAt(left, left.length - commonEnd) !== left.length - commonEnd ||
      splitAt(right, right.length - commonEnd) !== right.length - commonEnd)
  )
    commonEnd--;

  return [left, right].map((text, index) => {
    const end = text.length - commonEnd;
    const context = splitAt(text, Math.max(0, start - 64));
    const tail = splitAt(text, Math.min(text.length, end + 64));
    const cut = end - start > 1600;
    const edit = cut
      ? text.slice(start, splitAt(text, start + 800)) +
        " … " +
        text.slice(splitAt(text, end - 800), end)
      : text.slice(start, end);
    return {
      line: index ? newLine : oldLine,
      prefix: (context ? "…" : "") + text.slice(context, start),
      edit: edit.trim()
        ? edit
        : edit
            .replaceAll(" ", "·")
            .replaceAll("\t", "⇥")
            .replace(/\r?\n/g, "↵\n"),
      suffix: text.slice(end, tail) + (tail < text.length ? "…" : ""),
      cut,
    };
  });
}

export function draftChanges(before: DraftText, after: DraftText) {
  const changes =
    before.title === after.title ? [] : [comparison(before.title, after.title)];
  if (before.body === after.body) return changes;

  // 带上原换行符，末尾空行与 Markdown 硬换行也参与对比。超长文档只标记差异范围。
  const lines = (text: string) => (text ? text.split(/(?<=\n)/, 10001) : []);
  const a = lines(before.body),
    b = lines(after.body);
  if (a.length > 10000 || b.length > 10000) {
    changes.push(comparison(before.body, after.body, -1, -1));
    return changes;
  }
  let start = 0,
    endA = a.length,
    endB = b.length;
  while (start < endA && start < endB && a[start] === b[start]) start++;
  while (endA > start && endB > start && a[endA - 1] === b[endB - 1]) {
    endA--;
    endB--;
  }
  const rows = endA - start,
    cols = endB - start;
  const add = (i: number, j: number, u: number, v: number) =>
    changes.push(
      comparison(
        a.slice(start + i, start + u).join(""),
        b.slice(start + j, start + v).join(""),
        start + i + 1,
        start + j + 1,
      ),
    );

  // 只在改动范围内计算最长公共子序列，限制矩阵大小，整篇替换时不做平方级比较。
  if (!rows || !cols || rows * cols > 250000) {
    add(0, 0, rows, cols);
    return changes;
  }
  // 编号复用相同行，避免多次逐字比较很长的代码或表格行。
  const ids = new Map<string, number>();
  const identify = (line: string) => {
    if (!ids.has(line)) ids.set(line, ids.size);
    return ids.get(line)!;
  };
  const oldLines = a.slice(start, endA).map(identify);
  const newLines = b.slice(start, endB).map(identify);
  const lengths = new Uint16Array((rows + 1) * (cols + 1));
  const at = (i: number, j: number) => i * (cols + 1) + j;
  for (let i = rows - 1; i >= 0; i--) {
    for (let j = cols - 1; j >= 0; j--) {
      lengths[at(i, j)] =
        oldLines[i] === newLines[j]
          ? lengths[at(i + 1, j + 1)] + 1
          : Math.max(lengths[at(i + 1, j)], lengths[at(i, j + 1)]);
    }
  }
  let i = 0,
    j = 0,
    oldStart = 0,
    newStart = 0;
  while (i < rows && j < cols) {
    if (oldLines[i] === newLines[j]) {
      if (i !== oldStart || j !== newStart) add(oldStart, newStart, i, j);
      oldStart = ++i;
      newStart = ++j;
    } else if (lengths[at(i + 1, j)] >= lengths[at(i, j + 1)]) i++;
    else j++;
  }
  if (oldStart < rows || newStart < cols) add(oldStart, newStart, rows, cols);
  return changes;
}
