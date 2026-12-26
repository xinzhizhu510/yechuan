import { flowchartSVG } from "./flowchart.ts";

// elkjs 会在没有 document 的线程里接管 onmessage。这里需要它的同步布局实现，
// 并允许 beautiful-mermaid 在初始化后恢复 self。兼容设置仅限专用绘图线程。
Object.defineProperties(globalThis, {
  document: { value: null, configurable: true },
  self: { value: globalThis, writable: true, configurable: true },
});
self.onmessage = ({ data }) => {
  try {
    self.postMessage(flowchartSVG(data.source, data.colors) ?? null);
  } catch {
    // 错误可能包含私有正文，只回传失败状态。
    self.postMessage(null);
  }
};
