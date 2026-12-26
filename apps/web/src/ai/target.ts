import type { EditorView } from "@codemirror/view";
import type { Heading } from "@/workspace";
import { sourceOffset } from "@/comments/anchor";
import type { EditorTarget } from "./types";

// CodeMirror 把 CRLF 当一个换行符。服务端按保存原文的 UTF-16 偏移校验，不能直接套用编辑器坐标。
export function editorTarget(
  view: EditorView,
  body: string,
  headings: Heading[],
): EditorTarget {
  const { doc, selection } = view.state;
  const { from, to, head } = selection.main;
  const offset = (n: number) => sourceOffset(body, n);
  const row = doc.lineAt(head).number;
  const heading = headings.findLast((h) => h.line <= row);
  const end =
    heading &&
    headings.find((h) => h.line > heading.line && h.level <= heading.level);
  return {
    body,
    cursor: offset(head),
    selection:
      from === to ? undefined : { start: offset(from), end: offset(to) },
    section: heading
      ? {
          start: offset(doc.line(heading.line).from),
          end: end ? offset(doc.line(end.line).from) : body.length,
        }
      : undefined,
  };
}
