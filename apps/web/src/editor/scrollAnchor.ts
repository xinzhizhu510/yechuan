import type { EditorView } from "@codemirror/view";
import type { Block } from "@/workspace";

// 只记录源行和段内进度，不缓存文档内容或依赖上一次排版的坐标。
export type ScrollAnchor =
  "top" | "bottom" | { line: number; fraction: number };

type Layout = {
  area: HTMLElement;
  count: number;
  line: (index: number) => number;
  offset: (index: number) => number;
};

export function editorLayout(
  area: HTMLElement,
  view: EditorView,
  blocks: Block[],
): Layout {
  const doc = view.state.doc;
  const origin =
    view.documentTop - area.getBoundingClientRect().top + area.scrollTop;
  return {
    area,
    count: blocks.length,
    line: (i) => blocks[i].start,
    offset(i) {
      // CodeMirror 只挂载视口附近的行，未挂载的段落也要能按高度树定位。
      const line = doc.line(Math.min(blocks[i].start, doc.lines));
      return origin + view.lineBlockAt(line.from).top;
    },
  };
}

export function previewLayout(
  area: HTMLElement,
  nodes = area.querySelectorAll<HTMLElement>("[data-line]"),
): Layout {
  const origin = area.scrollTop - area.getBoundingClientRect().top;
  return {
    area,
    count: nodes.length,
    line: (i) => Number(nodes[i].dataset.line),
    offset: (i) => origin + nodes[i].getBoundingClientRect().top,
  };
}

// 只读源码是一个保留换行的文本节点。切换时按源行起点测量，不改写正文或拆分复制内容。
export function sourceLayout(
  area: HTMLElement,
  pre: HTMLElement,
  blocks: Block[],
): Layout {
  const text = pre.firstChild;
  const content = text?.textContent ?? "";
  const starts = [0];
  for (const match of content.matchAll(/\r\n?|\n/g))
    starts.push(match.index + match[0].length);
  const range = document.createRange();
  const origin = area.scrollTop - area.getBoundingClientRect().top;
  return {
    area,
    count: text ? blocks.length : 0,
    line: (i) => blocks[i].start,
    offset(i) {
      if (!text) return 0;
      const start = starts[blocks[i].start - 1] ?? 0;
      range.setStart(text, start);
      range.setEnd(text, Math.min(start + 1, content.length));
      return origin + range.getBoundingClientRect().top;
    },
  };
}

// 首段前的文档名和空白视为第 0 行，末段之后包含编辑区底部留白。
function segment(
  layout: Layout,
  key: (index: number) => number,
  value: number,
) {
  let lo = 0,
    hi = layout.count;
  while (lo < hi) {
    const mid = (lo + hi) >>> 1;
    if (key(mid) <= value) lo = mid + 1;
    else hi = mid;
  }
  const start = lo ? layout.offset(lo - 1) : 0;
  const end = lo < layout.count ? layout.offset(lo) : layout.area.scrollHeight;
  return {
    start,
    height: Math.max(1, end - start),
    line: lo ? layout.line(lo - 1) : 0,
  };
}

export function captureAnchor(layout: Layout): ScrollAnchor {
  const { scrollTop, scrollHeight, clientHeight } = layout.area;
  if (scrollTop <= 0) return "top";
  if (scrollHeight - clientHeight - scrollTop <= 1) return "bottom";
  const { start, height, line } = segment(layout, layout.offset, scrollTop);
  return { line, fraction: (scrollTop - start) / height };
}

export function anchorTop(layout: Layout, anchor: ScrollAnchor) {
  if (anchor === "top") return 0;
  if (anchor === "bottom")
    return layout.area.scrollHeight - layout.area.clientHeight;
  const { start, height } = segment(layout, layout.line, anchor.line);
  return start + height * anchor.fraction;
}
