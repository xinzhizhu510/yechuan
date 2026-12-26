import type { DiagramColors } from "beautiful-mermaid";

let worker: Worker | undefined;
let idle: number | undefined;
let queue = Promise.resolve();
function stop() {
  worker?.terminate();
  worker = undefined;
}

// 同一页上的图串行排版，限制线程和内存。取消已卸载的任务，避免切换文档后展示旧结果。
export function drawFlowchart(
  source: string,
  colors: DiagramColors,
  signal: AbortSignal,
) {
  const next = queue
    .then(
      () =>
        new Promise<string | null>((resolve) => {
          if (signal.aborted) return resolve(null);
          window.clearTimeout(idle);
          worker ??= new Worker(
            new URL("./flowchart.worker.ts", import.meta.url),
            { type: "module" },
          );
          const current = worker;
          const timeout = window.setTimeout(cancel, 10000);
          function cancel() {
            stop();
            finish(null);
          }
          function finish(svg: string | null) {
            current.onmessage = current.onerror = null;
            signal.removeEventListener("abort", cancel);
            window.clearTimeout(timeout);
            idle = window.setTimeout(stop, 30000);
            resolve(svg);
          }
          signal.addEventListener("abort", cancel, { once: true });
          current.onmessage = ({ data }) => finish(data);
          current.onerror = cancel;
          current.postMessage({ source, colors });
        }),
    )
    .catch(() => null);
  queue = next.then(() => {});
  return next;
}
