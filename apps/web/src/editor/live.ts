import { syntaxTree } from "@codemirror/language";
import {
  StateEffect,
  StateField,
  type EditorState,
  type Range,
} from "@codemirror/state";
import { Decoration, EditorView } from "@codemirror/view";
import { blockGap } from "@/typography";
import { decorateCode, liveCodeTheme, type CodeCache } from "./liveCode";
import { FlowchartPreview, Marker, MediaPreview } from "./liveWidgets";

// 正文一直由 CodeMirror 绘制。普通字符不替换成 HTML，点击、跨行拖选和输入法
// 都使用编辑器原生的 UTF-16 位置。只在光标进入标记附近时展开对应的源码。
export const liveFocus = StateEffect.define<boolean>();
const refreshAfterInput = StateEffect.define<void>();
type Toggle = {
  from: number;
  to: number;
  hidden: Range<Decoration>;
  shown?: Range<Decoration>;
};
const quiet = Decoration.mark({ class: "text-muted-foreground" });
const headingPattern = /^(ATX|Setext)Heading([1-6])$/;
const inlineStyles: Record<string, string> = {
  StrongEmphasis: "strong",
  Emphasis: "em",
  Strikethrough: "del",
  InlineCode: "code",
  Highlight: "mark",
};

function layout(state: EditorState, previousCode?: CodeCache) {
  const code: CodeCache = new Map();
  const fixed: Range<Decoration>[] = [];
  const toggles: Toggle[] = [];
  const doc = state.doc;
  const tree = syntaxTree(state);
  function marker(
    from: number,
    to: number,
    glyph?: string,
    start = from,
    end = to,
  ) {
    if (from >= to) return;
    toggles.push({
      from: start,
      to: end,
      hidden: Decoration.replace({
        widget: glyph ? new Marker(glyph) : undefined,
      }).range(from, to),
      shown: quiet.range(from, to),
    });
  }
  function line(at: number, className: string) {
    fixed.push(
      Decoration.line({ class: className }).range(doc.lineAt(at).from),
    );
  }
  // 只处理顶层块之间的分隔行。保留空行的光标位置，不压缩代码、表格、列表里的换行。
  let previous: { end: number; level?: number; headingEnd: number } | undefined;
  for (let node = tree.topNode.firstChild; node; node = node.nextSibling) {
    const first = doc.lineAt(node.from);
    const last = doc.lineAt(Math.max(node.from, node.to - 1));
    const title = headingPattern.exec(node.name);
    const level = title ? Number(title[2]) : undefined;
    if (previous) {
      const gap = blockGap(previous.level, level);
      if (first.number > previous.end + 1) {
        for (let n = previous.end + 1; n < first.number; n++) {
          const blank = doc.line(n);
          if (!blank.text.trim())
            fixed.push(
              Decoration.line({
                class: "cm-md-blank",
                attributes: {
                  "data-md-gap": n === previous.end + 1 ? gap : "paragraph",
                },
              }).range(blank.from),
            );
        }
      } else if (level) {
        // Markdown 允许标题紧贴上一段。缺少分隔行时把段距放到标题内部。
        fixed.push(
          Decoration.line({ attributes: { "data-md-gap": gap } }).range(
            first.from,
          ),
        );
      } else if (previous.level) {
        line(previous.headingEnd, "cm-md-heading-end");
      }
    }
    previous = {
      end: last.number,
      level,
      headingEnd:
        title?.[1] === "Setext" && last.number > first.number
          ? doc.line(last.number - 1).from
          : last.from,
    };
  }
  tree.iterate({
    enter(ref) {
      const { name, from, to } = ref;
      if (to <= from) return;
      if (name === "FencedCode" || name === "CodeBlock") {
        // 顶层围栏闭合后才折叠，光标进入时沿用 CodeMirror 原文和选区。
        if (name === "FencedCode" && ref.node.parent?.name === "Document") {
          const info = ref.node.getChild("CodeInfo");
          const last = ref.node.lastChild;
          if (
            info &&
            /^mermaid(?:\s|$)/i.test(state.sliceDoc(info.from, info.to)) &&
            last?.name === "CodeMark" &&
            last.from > from
          ) {
            toggles.push({
              from,
              to,
              hidden: Decoration.replace({
                block: true,
                widget: new FlowchartPreview(
                  state.sliceDoc(from, to),
                  doc.lineAt(from).to + 1,
                ),
              }).range(from, to),
            });
            return false;
          }
        }
        decorateCode(
          state,
          from,
          to,
          name === "FencedCode",
          fixed,
          code,
          previousCode,
        );
        return false;
      }
      if (name === "Table" || name === "Image") {
        const table = name === "Table";
        // 仅整行的表格可以占用块级装饰。嵌在引用、列表里的表格保留原文。
        if (table && doc.lineAt(from).from !== from) return false;
        // 空单元格没有 TableCell 节点。按实际分隔符定位，避免后续列错位，也避开转义的竖线。
        const cells = table
          ? ref.node
              .getChildren("TableHeader")
              .concat(ref.node.getChildren("TableRow"))
              .map((row) => {
                const pipes = row.getChildren("TableDelimiter");
                const starts = pipes[0]?.from === row.from ? [] : [row.from];
                for (const pipe of pipes)
                  if (pipe.to < row.to) starts.push(pipe.to);
                return starts.map((start, i) => {
                  const cell = state.sliceDoc(start, starts[i + 1] ?? row.to);
                  return start + cell.length - cell.trimStart().length;
                });
              })
          : undefined;
        toggles.push({
          from,
          to,
          hidden: Decoration.replace({
            block: table,
            widget: new MediaPreview(state.sliceDoc(from, to), from, cells),
          }).range(from, to),
        });
        return false;
      }
      if (name === "HorizontalRule") {
        line(from, "cm-md-rule");
        marker(from, to);
        return false;
      }
      const heading = headingPattern.exec(name);
      if (heading) {
        const level = Number(heading[2]);
        fixed.push(
          Decoration.line({
            class: "cm-md-heading",
            attributes: { role: "heading", "aria-level": String(level) },
          }).range(doc.lineAt(from).from),
        );
        const prefix = ref.node.getChild("HeaderMark");
        if (prefix && heading[1] === "ATX") {
          const gap =
            state.sliceDoc(prefix.to, to).match(/^[ \t]+/)?.[0].length ?? 0;
          marker(
            prefix.from,
            prefix.to + gap,
            undefined,
            prefix.from,
            prefix.to,
          );
          const last = ref.node.lastChild;
          if (last?.name === "HeaderMark" && last.from !== prefix.from)
            marker(last.from, last.to);
        } else if (prefix) {
          // 下划线式标题的标记占单独一行。折叠时连同换行隐藏，保留标记处的源码编辑。
          const underline = doc.lineAt(prefix.from);
          if (
            underline.from > from &&
            !state.sliceDoc(underline.from, prefix.from).trim()
          ) {
            marker(
              underline.from - 1,
              underline.to,
              undefined,
              underline.from,
              underline.to,
            );
          } else marker(prefix.from, prefix.to);
        }
        return;
      }
      if (name === "QuoteMark") {
        line(from, "cm-md-quote");
        const space = state.sliceDoc(to, Math.min(to + 1, doc.length)) === " ";
        marker(from, space ? to + 1 : to, undefined, from, to);
      } else if (name === "ListMark") {
        line(from, "cm-md-list");
        if (/^[-+*]$/.test(state.sliceDoc(from, to))) marker(from, to, "•");
      } else if (name === "TaskMarker") {
        marker(
          from,
          to,
          state.sliceDoc(from, to).toLowerCase() === "[x]" ? "☑" : "☐",
        );
      } else if (name === "Link" || name === "Autolink") {
        const marks = ref.node.getChildren("LinkMark");
        if (marks.length < 2) return;
        const first = marks[0],
          last = marks[1];
        if (first.to < last.from)
          fixed.push(
            Decoration.mark({
              class: "font-medium underline underline-offset-2",
            }).range(first.to, last.from),
          );
        marker(first.from, first.to);
        marker(last.from, to);
      } else if (inlineStyles[name]) {
        const first = ref.node.firstChild,
          last = ref.node.lastChild;
        if (!first || !last || first.to >= last.from) return;
        fixed.push(
          Decoration.mark({ tagName: inlineStyles[name] }).range(
            first.to,
            last.from,
          ),
        );
        marker(first.from, first.to);
        marker(last.from, last.to);
        if (name === "InlineCode") return false;
      }
    },
  });
  return {
    code,
    tree,
    fixed: Decoration.set(fixed, true),
    hidden: Decoration.set(
      toggles.map((item) => item.hidden),
      true,
    ),
    toggles,
  };
}

function present(
  state: EditorState,
  plan: ReturnType<typeof layout>,
  focused: boolean,
) {
  const { head, anchor, empty } = state.selection.main;
  const active = focused
    ? plan.toggles.filter((toggle) => {
        const atHead = head >= toggle.from && head <= toggle.to;
        const atAnchor = anchor >= toggle.from && anchor <= toggle.to;
        return toggle.shown ? empty && atHead : atHead || atAnchor;
      })
    : [];
  // 普通文本间移动光标时直接复用全部装饰。只更新光标所在的标记范围。
  const visible = active.length
    ? plan.hidden.update({
        filterFrom: Math.min(...active.map((t) => t.hidden.from)),
        filterTo: Math.max(...active.map((t) => t.hidden.to)),
        filter: (_from, _to, value) =>
          !active.some((t) => t.hidden.value === value),
        add: active.flatMap((t) => (t.shown ? [t.shown] : [])),
        sort: true,
      })
    : plan.hidden;
  return { plan, focused, composing: false, fixed: plan.fixed, visible };
}

const presentation = StateField.define<ReturnType<typeof present>>({
  create: (state) => present(state, layout(state), false),
  update(previous, tr) {
    let focused = previous.focused;
    let input = previous.composing || tr.isUserEvent("input.type.compose");
    for (const effect of tr.effects) {
      if (effect.is(liveFocus)) focused = effect.value;
      if (effect.is(refreshAfterInput)) input = false;
    }
    // 选词期间不重建装饰，以免打断浏览器正在维护的组合输入。
    if (input)
      return {
        ...previous,
        focused,
        composing: true,
        fixed: previous.fixed.map(tr.changes),
        visible: previous.visible.map(tr.changes),
      };
    const changed =
      tr.docChanged ||
      previous.composing ||
      previous.plan.tree !== syntaxTree(tr.state);
    if (!changed && !tr.selection && focused === previous.focused)
      return previous;
    return present(
      tr.state,
      changed ? layout(tr.state, previous.plan.code) : previous.plan,
      focused,
    );
  },
  provide: (field) => [
    EditorView.decorations.from(field, (value) => value.fixed),
    EditorView.decorations.from(field, (value) => value.visible),
  ],
});

// compositionend 时 CodeMirror 可能还没有读取最后一次 DOM 变更。
// 只在编辑器已接收上屏文字后刷新排版，避免提前 dispatch 清空待处理的变更。
export function refreshLiveAfterInput(view: EditorView) {
  if (view.state.field(presentation, false)?.composing)
    view.dispatch({ effects: refreshAfterInput.of(undefined) });
}

export const liveBlocks = [
  presentation,
  liveCodeTheme,
  EditorView.focusChangeEffect.of((_state, value) => liveFocus.of(value)),
  EditorView.contentAttributes.of({
    class: "prose prose-neutral dark:prose-invert max-w-none wrap-anywhere",
  }),
  EditorView.theme({
    "&": { backgroundColor: "transparent" },
    ".cm-scroller": { fontFamily: "inherit" },
    ".cm-content": {
      fontSize: "inherit",
      padding: "0",
      caretColor: "var(--primary)",
    },
    ".cm-line": { paddingInline: "0" },
    ".cm-md-blank": { lineHeight: "var(--md-gap)" },
    ".cm-md-heading": {
      paddingBlockStart: "calc(var(--md-gap, 0em) / var(--md-heading-size))",
    },
    ".cm-md-heading-end": { paddingBlockEnd: "var(--md-heading-after)" },
    ".cm-md-list": {
      paddingInlineStart: "1.625em",
      textIndent: "-1em",
    },
    ".cm-md-list + .cm-md-list": { paddingBlockStart: "0.1875em" },
    ".cm-md-quote": {
      borderInlineStart: "0.1875em solid var(--tw-prose-quote-borders)",
      paddingInlineStart: "0.875em",
      color: "var(--muted-foreground)",
    },
    ".cm-md-rule": {
      background:
        "linear-gradient(var(--border),var(--border)) center / 100% 1px no-repeat",
    },
  }),
];
