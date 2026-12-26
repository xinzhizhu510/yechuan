import { Worker } from "node:worker_threads";
import { once } from "node:events";
import { EditorState } from "@codemirror/state";
import { markdown } from "@codemirror/lang-markdown";
import { languageChange } from "../apps/web/src/editor/codeTarget.ts";
import assert from "node:assert/strict";
import { test } from "node:test";
import { format } from "../apps/web/src/editor/commands.ts";
import { flowchartSVG } from "../apps/web/src/lib/flowchart.ts";
import { render } from "../apps/web/src/workspace.ts";

test("流程图命令选中可编辑的示例，原文和行号不被静态图片替换", () => {
  const { insert, anchor, head } = format("", 0, 0, "mermaid");
  const content = render(insert + "\n## 下一段");
  const [block, heading] = content.blocks;
  assert.equal(block.language, "mermaid");
  assert.equal(block.code, insert.slice(anchor, head) + "\n");
  assert.match(block.html, /language-mermaid/);
  assert.equal(heading.start, 8);
  const svg = flowchartSVG(block.code!);
  assert.ok(svg);
  assert.match(svg, /^<svg /);
  assert.match(svg, /提交草稿/);
  assert.match(svg, /退回修改/);
  assert.match(svg, /data-shape="diamond"/);
  assert.doesNotMatch(
    svg,
    /@import|fonts\.google|<script|<foreignObject|<image|href=/i,
  );
});
test("已选内容只增加围栏，兼容 graph、注释、中文标签和明暗配色", () => {
  const source = "%% 订单示例\ngraph TD;\nA[提交] --> B[完成];";
  const edit = format(source, 0, source.length, "mermaid");
  assert.equal(edit.insert.slice(edit.anchor, edit.head), source);
  const svg = flowchartSVG(source, {
    bg: "#161616",
    fg: "#ffffff",
    accent: "#66ffaa",
  });
  assert.ok(svg);
  assert.match(svg, /--accent:#66ffaa/);
  assert.match(svg, /完成/);
  const nested = render("> ~~~mermaid\n> flowchart TD\n> A --> B\n> ~~~");
  assert.equal(nested.blocks[0].code, undefined);
  assert.match(nested.html, /language-mermaid/);
});
test("拒绝非流程图、断开的箭头、外部资源、交互、样式和超限输入，保留已转义源码", () => {
  for (const source of [
    "sequenceDiagram\nA->>B: 消息",
    "flowchart TD",
    "flowchart LR\nA -->",
    "graph LR\nA[<img src=x>]",
    "graph LR\nA[&#60;script&#62;]",
    'graph LR\nA-->B\nclick A "https://example.org"',
    "%%{init: {}}%%\ngraph TD\nA-->B",
    "graph LR\nA-->B\nstyle A fill:url(x)",
    "graph LR\nA[" + "x".repeat(16384) + "]",
    "graph LR\n" + "A --> B\n".repeat(200),
    "flowchart TD\n" +
      Array.from({ length: 101 }, (_, i) => "N" + i).join("\n"),
  ])
    assert.equal(flowchartSVG(source), undefined, source.slice(0, 40));
  const invalid = render("~~~mermaid\ngraph LR\nA[<img src=x>]\n~~~\n\n后文");
  assert.doesNotMatch(invalid.html, /<img/);
  assert.match(invalid.html, /&lt;img/);
  assert.match(invalid.blocks[1].html, /后文/);
});

test("将已有围栏标为流程图时保留缩进与图形源码，不嵌套围栏", () => {
  const original = "  ~~~text\n  flowchart LR\n  A --> B\n  ~~~";
  const state = EditorState.create({
    doc: original,
    extensions: [markdown()],
    selection: { anchor: 12 },
  });
  const changes = languageChange(state, "mermaid");
  assert.ok(changes);
  const updated = state.update({ changes }).state.doc.toString();
  assert.equal(updated, original.replace("text", "mermaid"));
  const content = render(updated);
  assert.equal(content.blocks.length, 1);
  assert.equal(content.blocks[0].language, "mermaid");
  assert.ok(flowchartSVG(content.blocks[0].code!));
});

test("专用绘图线程在只读 self 环境中可连续处理多图，错误后仍可排版", async () => {
  // 在独立线程模拟浏览器的只读 self，避免库初始化影响本进程及其他用例。
  const moduleURL = new URL(
    "../apps/web/src/lib/flowchart.worker.ts",
    import.meta.url,
  );
  const worker = new Worker(
    `
    import { parentPort } from "node:worker_threads";
    Object.defineProperty(globalThis, "self", { get() { return globalThis }, configurable:true });
    globalThis.postMessage = data => parentPort.postMessage(data);
    await import(` +
      JSON.stringify(moduleURL.href) +
      `);
    parentPort.on("message", data => globalThis.onmessage({ data }));
  `,
    { eval: true },
  );
  try {
    for (const source of [
      "graph TD\nA --> B",
      "flowchart TD\nA -->",
      "flowchart LR\nX --> Y",
    ]) {
      const response = once(worker, "message", {
        signal: AbortSignal.timeout(5000),
      });
      worker.postMessage({ source });
      const [result] = await response;
      if (source.endsWith("-->")) assert.equal(result, null);
      else assert.match(result, /^<svg/);
    }
  } finally {
    await worker.terminate();
  }
});
