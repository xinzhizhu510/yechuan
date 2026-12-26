import { ensureSyntaxTree, syntaxTree } from "@codemirror/language";
import type { EditorState } from "@codemirror/state";

export type CodeTarget = {
  from: number;
  to: number;
  language: string;
  indent: string;
  fence: string;
};

// 允许从围栏开头选到下一行行首，但跨到正文或第二个代码块就不自动扩大范围。
export function codeTarget(
  state: EditorState,
  onDemand = false,
  allowEmpty = false,
): CodeTarget | { error: string } | undefined {
  if (state.selection.ranges.length !== 1) return;
  const { doc } = state;
  const { from, to, empty } = state.selection.main;
  const tree =
    (onDemand && ensureSyntaxTree(state, doc.length, 60)) || syntaxTree(state);
  const selected = empty ? "" : doc.sliceString(from, to);
  const start = from + selected.length - selected.trimStart().length;
  const end = from + selected.trimEnd().length;
  if (!empty && start >= end) return;
  const first = doc.lineAt(start);
  const pos = empty
    ? Math.max(start, first.from + first.text.search(/\S/))
    : start;
  let node = tree.resolve(pos, pos === first.to && pos > first.from ? -1 : 1);
  while (node.parent && node.name !== "FencedCode") node = node.parent;
  if (node.name !== "FencedCode") {
    // 直接选中粘贴的 JSON 也可以整理，不自动给普通正文加围栏。
    const value = selected.trim();
    if (
      (value.endsWith("}") && /^\{\s*["}]/.test(value)) ||
      (value.endsWith("]") &&
        /^\[\s*(?:[\[{"\]\d-]|true\b|false\b|null\b)/.test(value))
    )
      return { from: start, to: end, language: "json", indent: "", fence: "" };
    return;
  }
  if (end > node.to) return;
  if (node.parent?.name !== "Document")
    return { error: "请在独立代码块中格式化，避免改变列表或引用的缩进。" };
  const [open, close] = node.getChildren("CodeMark");
  if (!open || !close) return { error: "请先补全代码块末尾的围栏。" };
  const info = node.getChild("CodeInfo");
  const opening = doc.lineAt(open.from);
  const closing = doc.lineAt(close.from);
  if (!allowEmpty && closing.number <= opening.number + 1)
    return { error: "代码块为空，请先输入代码。" };
  return {
    from: opening.to + 1,
    to: Math.max(opening.to + 1, closing.from - 1),
    language: info
      ? doc
          .sliceString(info.from, info.to)
          .trim()
          .split(/\s+/, 1)[0]
          .toLowerCase()
      : "",
    indent: doc.sliceString(opening.from, open.from),
    fence: doc.sliceString(open.from, open.to),
  };
}

// 只改开头围栏的第一个标记。保留作者写的缩进、文件名等附加信息和正文选区。
export function languageChange(state: EditorState, language: string) {
  if (!/^[\w+-]+$/.test(language)) return;
  const target = codeTarget(state, true, true);
  if (!target || "error" in target || !target.fence) return;
  const opening = state.doc.lineAt(target.from - 1);
  const start = target.indent.length + target.fence.length;
  const info = opening.text.slice(start);
  const from = opening.from + start + info.length - info.trimStart().length;
  return {
    from,
    to: from + (info.trimStart().match(/^\S+/)?.[0].length ?? 0),
    insert: language,
  };
}
