import { onBeforeUnmount, ref, watch, type Ref } from "vue";
import { isolateHistory } from "@codemirror/commands";
import { syntaxTree } from "@codemirror/language";
import type { EditorView, ViewUpdate } from "@codemirror/view";
import { toast } from "@/lib/feedback";
import { codeTarget } from "./codeTarget";
import type { FormatRequest, FormatResult } from "./formatCode.worker";
import type { Mode } from "./mode";

export function useCodeFormat(
  view: Ref<EditorView | undefined>,
  mode: Ref<Mode>,
  locked: Ref<boolean>,
) {
  const codeContext = ref<"block" | "selection">();
  const formatting = ref(false);
  let worker: Worker | undefined;
  let timeout: number | undefined;

  function stop() {
    worker?.terminate();
    worker = undefined;
    window.clearTimeout(timeout);
    formatting.value = false;
  }
  onBeforeUnmount(stop);
  watch([locked, mode], stop);

  function updateCodeContext(update?: ViewUpdate) {
    if (
      update &&
      !update.docChanged &&
      !update.selectionSet &&
      syntaxTree(update.startState) === syntaxTree(update.state)
    )
      return;
    const state = update?.state ?? view.value?.state;
    const target = state && codeTarget(state);
    codeContext.value = !target
      ? undefined
      : "error" in target || target.fence
        ? "block"
        : "selection";
  }

  function formatCode() {
    const cm = view.value;
    if (
      !cm ||
      formatting.value ||
      locked.value ||
      cm.compositionStarted ||
      mode.value === "preview"
    )
      return;
    const state = cm.state;
    const target = codeTarget(state, true);
    if (!target)
      return toast.error("请将光标放进一个代码块，或选中一段 JSON。");
    if ("error" in target) return toast.error(target.error);
    const { from, to, language, indent, fence } = target;
    const selection = state.selection.main;
    const raw = state.doc.sliceString(from, to);
    const cursor = Math.min(Math.max(selection.head - from, 0), raw.length);
    // Markdown 会移除与开头围栏相同的缩进，格式化后再补回这部分。
    const leading = new RegExp("^ {0," + indent.length + "}", "gm");
    const request: FormatRequest = {
      language,
      source: indent ? raw.replace(leading, "") : raw,
      cursor: indent
        ? raw.slice(0, cursor).replace(leading, "").length
        : cursor,
    };

    const finish = (result: FormatResult) => {
      stop();
      // 格式化期间仍可继续输入。旧版本的结果不能覆盖新草稿或把光标拉回原处。
      if (
        cm !== view.value ||
        !cm.dom.isConnected ||
        locked.value ||
        cm.state.readOnly ||
        cm.compositionStarted ||
        cm.state.doc !== state.doc ||
        !cm.state.selection.eq(state.selection)
      )
        return toast.error("正文或选区已变化，未应用格式化结果。");
      if ("error" in result) return toast.error(result.error);
      const { formatted, cursorOffset } = result;
      const insert = indent ? formatted.replace(/^/gm, indent) : formatted;
      const closesFence =
        fence &&
        new RegExp(
          "^ {0,3}" + fence[0] + "{" + fence.length + ",}[ \\t]*$",
          "m",
        ).test(insert);
      if (!insert.trim() || closesFence)
        return toast.error("格式化可能破坏代码块边界，已保留原文。");
      if (raw === insert) return toast.success("代码已是规范格式");
      const changes = state.changes({ from, to, insert });
      const doc = changes.apply(state.doc);
      if (
        doc.length > 1 << 20 ||
        new TextEncoder().encode(doc.toString()).length > 1 << 20
      )
        return toast.error("格式化后正文超过 1 MiB，已保留原文。");

      let next: { anchor: number; head?: number } = selection.map(changes);
      if (!selection.empty) {
        const left = Math.min(from, selection.from);
        const right = Math.max(to, selection.to) + insert.length - (to - from);
        next =
          selection.anchor < selection.head
            ? { anchor: left, head: right }
            : { anchor: right, head: left };
      } else if (selection.head >= from && selection.head <= to) {
        const before = formatted.slice(0, Math.max(0, cursorOffset));
        const offset =
          before.length + indent.length * before.split("\n").length;
        next = { anchor: from + Math.min(offset, insert.length) };
      }
      cm.dispatch({
        changes,
        selection: next,
        annotations: isolateHistory.of("full"),
        userEvent: "input.formatCode",
      });
      cm.focus();
      toast.success("代码已格式化");
    };

    formatting.value = true;
    try {
      const task = new Worker(
        new URL("./formatCode.worker.ts", import.meta.url),
        { type: "module" },
      );
      worker = task;
      task.onmessage = (event: MessageEvent<FormatResult>) => {
        if (worker === task) finish(event.data);
      };
      task.onerror = (event) => {
        event.preventDefault();
        if (worker === task)
          finish({ error: "代码格式化工具加载失败，请刷新后重试。" });
      };
      timeout = window.setTimeout(() => {
        if (worker === task)
          finish({ error: "格式化超时，请缩小代码块后重试。" });
      }, 15000);
      task.postMessage(request);
    } catch {
      stop();
      toast.error("无法启动代码格式化工具，请刷新后重试。");
    }
  }
  return { codeContext, formatting, updateCodeContext, formatCode };
}
