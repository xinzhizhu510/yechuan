import { h, render as mount } from "vue";
import MarkdownCode from "@/components/MarkdownCode.vue";
import { EditorView, WidgetType } from "@codemirror/view";
import {
  mountMarkdownScroll,
  unmountMarkdownScroll,
} from "@/lib/markdownScroll";
import { render } from "@/workspace";

// 这里只替换 Markdown 符号，原始字符仍留在文档中，复制和撤销都使用源码。
export class Marker extends WidgetType {
  constructor(readonly glyph: string) {
    super();
  }
  eq(other: Marker) {
    return other.glyph === this.glyph;
  }
  toDOM() {
    const span = document.createElement("span");
    span.className = "text-muted-foreground";
    span.textContent = this.glyph;
    return span;
  }
  ignoreEvent() {
    return false;
  }
}

export class MediaPreview extends WidgetType {
  constructor(
    readonly source: string,
    readonly from: number,
    readonly cells?: readonly number[][],
  ) {
    super();
  }
  eq(other: MediaPreview) {
    return this.source === other.source && this.from === other.from;
  }
  toDOM(view: EditorView) {
    const table = this.cells;
    const element: HTMLElement = document.createElement(table ? "div" : "span");
    element.className = table
      ? "flow-root min-w-0 whitespace-normal wrap-anywhere"
      : "inline-block max-w-full align-middle";
    // 图片地址和表格统一走工作区的安全渲染器，不直接拼接用户输入。
    element.innerHTML = render(this.source).html;
    if (table) mountMarkdownScroll(element);
    if (!table && element.firstElementChild?.tagName === "P")
      element.replaceChildren(...element.firstElementChild.childNodes);
    element.addEventListener("mousedown", (event) => {
      if (event.button !== 0 || !(event.target instanceof Element)) return;
      const cell = event.target.closest("th, td");
      // 表格空白与滚动条交给滚动视口，只有单元格点击才定位到源码。
      if (table && !cell) return;
      event.preventDefault();
      let anchor = this.from;
      if (
        table &&
        cell instanceof HTMLTableCellElement &&
        cell.parentElement instanceof HTMLTableRowElement
      ) {
        anchor = table[cell.parentElement.rowIndex]?.[cell.cellIndex] ?? anchor;
      }
      view.dispatch({ selection: { anchor }, userEvent: "select.pointer" });
      view.focus();
    });
    return element;
  }
  destroy(element: HTMLElement) {
    unmountMarkdownScroll(element);
  }
}

export class FlowchartPreview extends WidgetType {
  constructor(
    readonly source: string,
    readonly anchor: number,
  ) {
    super();
  }
  eq(other: FlowchartPreview) {
    return other.source === this.source && other.anchor === this.anchor;
  }
  toDOM(view: EditorView) {
    const element = document.createElement("div");
    const block = render(this.source).blocks[0];
    mount(
      h(MarkdownCode, {
        block,
        live: true,
        onResize: () => view.requestMeasure(),
      }),
      element,
    );
    element.addEventListener("mousedown", (event) => {
      if (event.button !== 0) return;
      event.preventDefault();
      view.dispatch({
        selection: { anchor: this.anchor },
        userEvent: "select.pointer",
      });
      view.focus();
    });
    return element;
  }
  destroy(element: HTMLElement) {
    mount(null, element);
  }
}
