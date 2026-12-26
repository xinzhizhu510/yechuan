import { h, render, type ObjectDirective, type VNode } from "vue";
import { ScrollArea } from "@/components/ui/scroll-area";

const hosts = new WeakMap<HTMLElement, HTMLElement[]>();

// v-html 和 CodeMirror 的表格都来自工作区渲染器。只移动已渲染的节点，
// 不重新解析正文，保留代码高亮、分享资源标记及表格单元格的位置。
export function mountMarkdownScroll(root: HTMLElement) {
  const areas: HTMLElement[] = [];
  for (const boundary of root.querySelectorAll<HTMLElement>(
    "[data-md-scroll]",
  )) {
    const code = boundary.dataset.mdScroll === "code";
    const content = code ? boundary : boundary.firstElementChild;
    if (!content) continue;
    const host = document.createElement("div");
    boundary.replaceWith(host);
    if (code) {
      // Typography 默认给 pre 开启横滚。展开到原始行宽，仅让外层视口滚动和接收焦点。
      boundary.classList.remove("overflow-x-auto", "overscroll-x-contain");
      boundary.classList.add("w-max", "min-w-full", "overflow-visible");
      boundary.removeAttribute("tabindex");
    }
    render(
      h(
        ScrollArea,
        {
          orientation: "horizontal",
          viewportLabel: code ? "正文代码" : "正文表格",
          class: "min-w-0 max-w-full",
        },
        () =>
          h("div", {
            class: "md-block",
            onVnodeBeforeMount({ el }: VNode) {
              el!.append(content);
            },
          }),
      ),
      host,
    );
    areas.push(host);
  }
  if (areas.length) hosts.set(root, areas);
}

export function unmountMarkdownScroll(root: HTMLElement) {
  const areas = hosts.get(root);
  if (!areas) return;
  for (const host of areas) render(null, host);
  hosts.delete(root);
}

export const vMarkdownScroll: ObjectDirective<HTMLElement, string> = {
  mounted: mountMarkdownScroll,
  updated(root, { value, oldValue }) {
    // 正文未变时沿用原来的横向位置，例如复制代码或在其他段落输入。
    if (value === oldValue) return;
    unmountMarkdownScroll(root);
    mountMarkdownScroll(root);
  },
  beforeUnmount: unmountMarkdownScroll,
};
