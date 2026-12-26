import { syntaxTree } from "@codemirror/language";
import type { EditorState, Range } from "@codemirror/state";
import { Decoration, EditorView } from "@codemirror/view";
import { highlightCode, maxHighlightLength } from "@/lib/codeHighlight";
import { codeType } from "@/typography";

export const liveCodeTheme = EditorView.theme({
  ".cm-line.cm-live-code": {
    backgroundColor: "var(--muted)",
    fontFamily: "var(--font-mono)",
    ...codeType,
    paddingInline: "1em",
  },
  ".cm-live-code-start": {
    borderTopLeftRadius: "var(--radius)",
    borderTopRightRadius: "var(--radius)",
    paddingTop: "0.65em",
  },
  ".cm-live-code-end": {
    borderBottomLeftRadius: "var(--radius)",
    borderBottomRightRadius: "var(--radius)",
    paddingBottom: "0.65em",
  },
  ".cm-live-code-fence": { color: "var(--muted-foreground)" },
});

const codeLine = Decoration.line({ class: "hljs cm-live-code" });
export type CodeCache = Map<string, Range<Decoration>[]>;

// 只读取 Highlight.js 生成的 span 和转义实体。实体各占一个源码字符，
// 其余文本按 UTF-16 计数，保留原始换行、缩进和光标位置，不创建额外 DOM。
function markTokens(text: string, language: string): Range<Decoration>[] {
  const ranges: Range<Decoration>[] = [];
  const html = highlightCode(text, language);
  if (!html) return ranges;
  const tags = /<span class="([\w -]+)">|<\/span>|&(?:amp|lt|gt|quot|#x27);/g;
  const stack: { from: number; className: string }[] = [];
  let offset = 0;
  for (const match of html.matchAll(tags)) {
    const pos = match.index + offset;
    offset -= match[0].length;
    if (match[1]) stack.push({ from: pos, className: match[1] });
    else if (match[0] === "</span>") {
      const token = stack.pop();
      if (token && token.from < pos)
        ranges.push(
          Decoration.mark({ class: token.className }).range(token.from, pos),
        );
    } else offset++;
  }
  // 若库升级改变输出格式，放弃本块的着色，避免标记越界或覆盖相邻正文。
  if (stack.length || html.length + offset !== text.length) return [];
  return ranges;
}

export function decorateCode(
  state: EditorState,
  from: number,
  to: number,
  fenced: boolean,
  ranges: Range<Decoration>[],
  cache: CodeCache,
  previous?: CodeCache,
): void {
  const { doc } = state;
  const first = doc.lineAt(from);
  const last = doc.lineAt(to);
  // 交给 Markdown 解析器区分结束围栏和代码中的反引号，兼容引用与未闭合围栏。
  const opening = fenced ? syntaxTree(state).resolve(from, 1) : null;
  const closing = opening?.parent?.lastChild;
  const closed = closing?.name === "CodeMark" && closing.from > from;
  let pos = first.from;
  for (const line of doc.iterLines(first.number, last.number + 1)) {
    if (pos === first.from || pos === last.from) {
      let classes = "hljs cm-live-code";
      if (pos === first.from) classes += " cm-live-code-start";
      if (pos === last.from) classes += " cm-live-code-end";
      if ((fenced && pos === first.from) || (closed && pos === last.from))
        classes += " cm-live-code-fence";
      ranges.push(Decoration.line({ class: classes }).range(pos));
    } else ranges.push(codeLine.range(pos));
    pos += line.length + 1;
  }

  const info = opening?.nextSibling;
  const start = first.to + 1;
  const end = closed ? last.from : to;
  // 超长代码保留整块背景和编辑能力，避免同步分词阻塞输入。
  if (
    info?.name !== "CodeInfo" ||
    start >= end ||
    end - start > maxHighlightLength
  )
    return;
  const language = doc.sliceString(info.from, info.to).split(/\s+/, 1)[0];
  // 只沿用当前编辑器上一版的相对位置。其他段落打字不重新给整篇代码分词。
  const text = doc.sliceString(start, end);
  const key = language + "\n" + text;
  const tokens =
    cache.get(key) ?? previous?.get(key) ?? markTokens(text, language);
  cache.set(key, tokens);
  for (const token of tokens)
    ranges.push(token.value.range(start + token.from, start + token.to));
}
