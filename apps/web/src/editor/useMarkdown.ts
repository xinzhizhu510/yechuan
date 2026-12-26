import {
  onBeforeUnmount,
  useTemplateRef,
  onMounted,
  ref,
  shallowRef,
  watch,
  computed,
  nextTick,
  type Ref,
} from "vue";
import { useEventListener } from "@vueuse/core";
import { useTheme } from "@/composables/useTheme";
import { bodyLeading } from "@/typography";
import { oneDark } from "@codemirror/theme-one-dark";
import {
  Compartment,
  EditorState,
  Prec,
  Text,
  Transaction,
} from "@codemirror/state";
import { EditorView, keymap, placeholder, lineNumbers } from "@codemirror/view";
import {
  history,
  historyKeymap,
  defaultKeymap,
  undo,
  redo,
  undoDepth,
  redoDepth,
  indentWithTab,
} from "@codemirror/commands";
import { markdown, markdownLanguage } from "@codemirror/lang-markdown";
import {
  defaultHighlightStyle,
  syntaxHighlighting,
} from "@codemirror/language";
import { liveBlocks, liveFocus, refreshLiveAfterInput } from "./live";
import { toast } from "@/lib/feedback";
import { languageChange } from "./codeTarget";
import { useCodeFormat } from "./useCodeFormat";
import { format, type Format } from "./commands";
import { slashTools, type Action } from "./tools";
import type { Mode, Position } from "./mode";

const editorFocus = EditorView.theme({
  // 源码和即时编辑都已自动折行，滚动与预览同步统一由外层 ScrollArea 负责。
  ".cm-scroller": {
    overflow: "visible",
    height: "auto",
    lineHeight: bodyLeading,
  },
  "&.cm-focused": { outline: "none" },
  "&.cm-focused[data-keyboard-focus]": {
    outline: "2px solid var(--ring)",
    outlineOffset: "3px",
    borderRadius: "var(--radius-sm)",
  },
});

// 与阅读页的 markdown-it-mark 对齐。交给 Markdown 解析器处理转义和代码范围。
const highlight = { resolve: "Highlight", mark: "HighlightMark" };
const language = markdown({
  base: markdownLanguage,
  completeHTMLTags: false,
  extensions: {
    defineNodes: ["Highlight", "HighlightMark"],
    parseInline: [
      {
        name: "Highlight",
        after: "Emphasis",
        parse(cx, next, pos) {
          if (
            next !== 61 ||
            cx.char(pos + 1) !== 61 ||
            cx.char(pos + 2) === 61 ||
            cx.char(pos - 1) === 61
          )
            return -1;
          return cx.addDelimiter(
            highlight,
            pos,
            pos + 2,
            !!cx.slice(pos + 2, pos + 3).trim(),
            !!cx.slice(pos - 1, pos).trim(),
          );
        },
      },
    ],
  },
});

// 采纳建议、恢复版本或接收共享稿时仅替换有差异的部分。
// 保留两端的选区与撤销映射，且不能把 UTF-16 代理对拆成两次修改。
function changedRange(before: string, after: string) {
  let from = 0;
  const limit = Math.min(before.length, after.length);
  while (from < limit && before[from] === after[from]) from++;
  if (from && /[\uD800-\uDBFF]/.test(before[from - 1])) from--;
  let tail = 0;
  while (from + tail < limit && before.at(-tail - 1) === after.at(-tail - 1))
    tail++;
  if (tail && /[\uDC00-\uDFFF]/.test(before[before.length - tail])) tail--;
  return {
    from,
    to: before.length - tail,
    insert: after.slice(from, after.length - tail),
  };
}

export function useMarkdown(
  body: Ref<string>,
  mode: Ref<Mode>,
  locked: Ref<boolean>,
  position: Position,
  action: (id: Action) => void,
  upload: (file: File) => void,
  stale: () => boolean,
  undoAssistant: () => boolean,
) {
  const root = useTemplateRef<HTMLElement>("editorRoot"),
    view = shallowRef<EditorView>();
  const { codeContext, formatting, updateCodeContext, formatCode } =
    useCodeFormat(view, mode, locked);
  const canUndo = ref(false),
    canRedo = ref(false),
    level = ref(0),
    line = ref(1);
  const floating = shallowRef<{
    anchor: { getBoundingClientRect: () => DOMRect };
    slash: boolean;
  }>();
  const selected = ref(0),
    filter = ref("");
  const available = (id: Action) =>
    !stale() || !["image", "attach", "docLink"].includes(id);
  const options = computed(() =>
    slashTools.filter(
      (item) =>
        available(item.id) &&
        (item.name.includes(filter.value) ||
          item.id.toLowerCase().includes(filter.value.toLowerCase())),
    ),
  );
  const { dark } = useTheme();
  const theme = new Compartment();
  const appearance = () =>
    mode.value === "live"
      ? EditorView.darkTheme.of(dark.value)
      : dark.value
        ? oneDark
        : syntaxHighlighting(defaultHighlightStyle);
  watch(dark, () =>
    view.value?.dispatch({ effects: theme.reconfigure(appearance()) }),
  );
  const presentation = new Compartment(),
    access = new Compartment();
  const layout = () =>
    mode.value === "live"
      ? liveBlocks
      : [
          lineNumbers(),
          EditorView.contentAttributes.of({
            class: "font-mono",
          }),
        ];
  const permission = () => [
    EditorState.readOnly.of(locked.value),
    EditorView.editable.of(!locked.value),
  ];
  let frame = 0;
  let inputFrame = 0;
  let nativeComposition = false;
  let pendingInput: Text | undefined;
  let sentBody: string | undefined;
  let selecting = false;
  function publishInput(cm: EditorView) {
    const doc = pendingInput;
    pendingInput = undefined;
    if (!doc || doc !== cm.state.doc) return;
    const text = doc.toString();
    // 取消选词可能回到原文，不因 CodeMirror 统一换行而产生新草稿。
    if (text === (sentBody ?? body.value).replace(/\r\n?/g, "\n")) return;
    sentBody = text;
    body.value = text;
  }
  function updateSelection(cm: EditorView) {
    const { anchor, head } = cm.state.selection.main;
    position.anchor = anchor;
    position.head = head;
    const row = cm.state.doc.lineAt(head);
    line.value = row.number;
    level.value = /^(#{1,6})\s/.exec(row.text)?.[1].length ?? 0;
    canUndo.value = !!undoDepth(cm.state);
    canRedo.value = !!redoDepth(cm.state);
  }
  function finishInput(cm: EditorView) {
    if (inputFrame) return;
    // 部分浏览器在 compositionend 之后才提交最后一次 DOM 变更。
    // 等 CodeMirror 读取完毕再同步。连续选词及使用 EditContext 的平台以编辑器状态为准。
    inputFrame = requestAnimationFrame(() => {
      inputFrame = 0;
      if (cm !== view.value || !cm.dom.isConnected) return;
      if (cm.compositionStarted) {
        // 普通输入等待原生结束事件。EditContext 的组合事件可能不经过正文 DOM。
        if (!nativeComposition && cm.hasFocus) finishInput(cm);
        return;
      }
      nativeComposition = false;
      refreshLiveAfterInput(cm);
      publishInput(cm);
      updateSelection(cm);
      updateCodeContext();
      updateMenu(cm);
    });
  }
  // 替换跨行选区时，编辑器可能在 compositionstart 内先删除选区。
  // 捕获阶段只记状态，不调度任何会刷新正文的事务。
  useEventListener(
    root,
    "compositionstart",
    () => {
      nativeComposition = true;
      hide();
    },
    { capture: true },
  );
  // 键盘从其他控件进入正文时保留焦点提示，鼠标直接点字时只显示插入光标。
  useEventListener(
    document,
    "keydown",
    (event) => {
      const cm = view.value;
      if (cm && event.key === "Tab" && !cm.hasFocus)
        cm.dom.setAttribute("data-keyboard-focus", "");
    },
    { capture: true },
  );
  useEventListener(
    document,
    "pointerdown",
    (event) => {
      const cm = view.value;
      cm?.dom.removeAttribute("data-keyboard-focus");
      selecting =
        !!cm &&
        event.button === 0 &&
        event.target instanceof Node &&
        cm.contentDOM.contains(event.target);
      if (selecting) hide();
    },
    { capture: true },
  );
  useEventListener(window, ["pointerup", "pointercancel"], () => {
    if (!selecting) return;
    selecting = false;
    if (view.value) updateMenu(view.value);
  });
  function hide() {
    cancelAnimationFrame(frame);
    floating.value = undefined;
  }
  function updateMenu(cm: EditorView) {
    cancelAnimationFrame(frame);
    frame = requestAnimationFrame(() => {
      if (
        !cm.hasFocus ||
        selecting ||
        locked.value ||
        cm.compositionStarted ||
        inputFrame ||
        mode.value === "preview"
      )
        return hide();
      const { empty, head, from } = cm.state.selection.main;
      const row = cm.state.doc.lineAt(head);
      const match =
        empty && !codeContext.value
          ? /^\s*\/([\p{Letter}\d]*)$/u.exec(row.text.slice(0, head - row.from))
          : null;
      if (empty && !match) return hide();
      filter.value = match?.[1] ?? "";
      if (match && !options.value.length) return hide();
      const pos = cm.coordsAtPos(match ? head : from);
      if (!pos) return hide();
      // 编辑器只提供光标位置，碰撞检测和浮层定位交给 Popover。
      selected.value = 0;
      floating.value = {
        slash: !!match,
        anchor: {
          getBoundingClientRect: () =>
            new DOMRect(
              pos.left,
              pos.top,
              pos.right - pos.left,
              pos.bottom - pos.top,
            ),
        },
      };
    });
  }
  function command(id: Action, language?: string) {
    const cm = view.value;
    if (!cm || cm.compositionStarted || locked.value || !available(id)) return;
    // 已有围栏内直接修改语言，避免插入第二组反引号截断当前代码块。
    const tag =
      id === "mermaid" ? "mermaid" : id === "fence" ? language : undefined;
    if (tag && codeContext.value === "block") {
      hide();
      const changes = languageChange(cm.state, tag);
      if (changes) cm.dispatch({ changes, userEvent: "input.format" });
      else toast.error("请选择一个独立、完整的代码块再切换语言。");
      cm.focus();
      return;
    }
    if (id === "formatCode") {
      hide();
      formatCode();
      return;
    }
    if (floating.value?.slash) {
      const end = cm.state.selection.main.head;
      const from = end - filter.value.length - 1;
      if (from >= 0 && cm.state.sliceDoc(from, end) === "/" + filter.value)
        cm.dispatch({
          changes: { from, to: end, insert: "" },
          selection: { anchor: from },
        });
    }
    hide();
    if (id === "undo") {
      if (!undoAssistant()) undo(cm);
    } else if (id === "redo") redo(cm);
    else if (
      id.startsWith("ai") ||
      [
        "rename",
        "extract",
        "find",
        "docLink",
        "link",
        "image",
        "attach",
      ].includes(id)
    )
      return action(id);
    else {
      const { from, to } = cm.state.selection.main;
      const change = format(
        cm.state.doc.toString(),
        from,
        to,
        id as Format,
        language,
      );
      const { anchor, head, insert } = change;
      cm.dispatch({
        changes: { from: change.from, to: change.to, insert },
        selection: { anchor, head },
        scrollIntoView: true,
        userEvent: "input.format",
      });
    }
    cm.focus();
  }
  function insert(text: string) {
    const cm = view.value;
    if (!cm) return;
    cm.dispatch({
      ...cm.state.replaceSelection(text),
      scrollIntoView: true,
      userEvent: "input.insert",
    });
    cm.focus();
  }
  function jump(n: number) {
    const cm = view.value;
    if (!cm) return;
    const anchor = cm.state.doc.line(Math.min(n, cm.state.doc.lines)).from;
    cm.dispatch({
      selection: { anchor },
      effects: EditorView.scrollIntoView(anchor, { y: "start", yMargin: 12 }),
    });
    cm.focus();
  }
  function handleKey(e: KeyboardEvent) {
    if (
      e.defaultPrevented ||
      e.isComposing ||
      e.keyCode === 229 ||
      view.value?.compositionStarted ||
      locked.value
    )
      return false;
    if (floating.value && e.key === "Escape") {
      hide();
      return true;
    }
    // macOS 上 Option 会改变 key 的实际字符，因此优先检查物理按键。
    if (
      e.altKey &&
      e.shiftKey &&
      !e.ctrlKey &&
      !e.metaKey &&
      (e.code === "KeyF" || e.key.toLowerCase() === "f")
    ) {
      e.stopPropagation();
      if (!e.repeat) command("formatCode");
      return true;
    }
    if (floating.value?.slash) {
      if (e.key === "Enter" || (e.key === "Tab" && !e.shiftKey)) {
        const tool = options.value[selected.value];
        if (!tool) return false;
        command(tool.id);
        return true;
      }
      if (e.key === "ArrowDown" || e.key === "ArrowUp") {
        const n = options.value.length;
        if (!n) return false;
        selected.value =
          (selected.value + (e.key === "ArrowDown" ? 1 : -1) + n) % n;
        void nextTick(() =>
          document
            .querySelector('[data-command-index="' + selected.value + '"]')
            ?.scrollIntoView({ block: "nearest" }),
        );
        return true;
      }
    }
    if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey) {
      if (e.key.toLowerCase() === "z" && undoAssistant()) return true;
      const id: Action | undefined = (
        { b: "bold", i: "italic", k: "link", f: "find", e: "code" } as Record<
          string,
          Action
        >
      )[e.key.toLowerCase()];
      if (id) {
        e.stopPropagation();
        command(id);
        return true;
      }
    }
    return false;
  }
  onMounted(() => {
    if (!root.value) return;
    const doc = Text.of(body.value.split(/\r\n?|\n/));
    const cap = (n: number) => Math.min(n, doc.length);
    const cm = new EditorView({
      parent: root.value,
      doc,
      selection: { anchor: cap(position.anchor), head: cap(position.head) },
      extensions: [
        editorFocus,
        presentation.of(layout()),
        access.of(permission()),
        EditorView.contentAttributes.of({
          "aria-label": "Markdown 正文",
          spellcheck: "false",
        }),
        EditorView.lineWrapping,
        history(),
        placeholder("输入 Markdown，或在行首输入 / 插入内容"),
        Prec.highest(
          EditorView.domEventHandlers({
            keydown: handleKey,
            blur(_event, cm) {
              selecting = false;
              hide();
              if (pendingInput || nativeComposition) finishInput(cm);
            },
            compositionend(_e, cm) {
              nativeComposition = false;
              finishInput(cm);
            },
            paste(e) {
              const file = e.clipboardData?.files[0];
              if (!file) return false;
              upload(file);
              return true;
            },
            drop(e, cm) {
              const file = e.dataTransfer?.files[0];
              if (!file) return false;
              const pos = cm.posAtCoords({ x: e.clientX, y: e.clientY });
              if (pos !== null) cm.dispatch({ selection: { anchor: pos } });
              upload(file);
              return true;
            },
          }),
        ),
        language,
        theme.of(appearance()),
        keymap.of([...historyKeymap, ...defaultKeymap, indentWithTab]),
        EditorView.updateListener.of((u) => {
          // 组合输入只在本编辑器内更新。中间拼音不进入预览、恢复记录或自动保存。
          if (u.docChanged)
            pendingInput = u.transactions.some(
              (t) => t.docChanged && !t.annotation(Transaction.remote),
            )
              ? u.state.doc
              : undefined;
          if (
            inputFrame ||
            nativeComposition ||
            u.view.compositionStarted ||
            u.transactions.some((t) => t.isUserEvent("input.type.compose"))
          ) {
            if (u.docChanged || u.selectionSet) finishInput(u.view);
            return;
          }
          updateCodeContext(u);
          if (u.docChanged || u.selectionSet) {
            publishInput(u.view);
            updateSelection(u.view);
            if (u.transactions.some((t) => t.isUserEvent("input.formatCode")))
              hide();
            else updateMenu(u.view);
          }
        }),
      ],
    });
    view.value = cm;
    updateCodeContext();
    updateSelection(cm);
  });
  watch(locked, () =>
    view.value?.dispatch({ effects: access.reconfigure(permission()) }),
  );
  watch(mode, (next, prev) => {
    hide();
    const cm = view.value;
    if (!cm || next === "preview" || next === prev) return;
    cm.dispatch({
      effects: [
        presentation.reconfigure(layout()),
        theme.reconfigure(appearance()),
      ],
    });
    if (next === "live" && cm.hasFocus)
      cm.dispatch({ effects: liveFocus.of(true) });
  });
  watch(body, (value) => {
    const cm = view.value;
    // 父组件回传上一笔本地输入时，下一次选词可能已经开始，不能把旧文本写回编辑器。
    const local = value === sentBody;
    sentBody = undefined;
    if (!cm || local) return;
    const before = cm.state.doc.toString();
    const after = value.replace(/\r\n?/g, "\n");
    if (before !== after) {
      cm.dispatch({
        changes: changedRange(before, after),
        annotations: [
          Transaction.addToHistory.of(false),
          Transaction.remote.of(true),
        ],
      });
    }
  });
  onBeforeUnmount(() => {
    cancelAnimationFrame(frame);
    cancelAnimationFrame(inputFrame);
    view.value?.destroy();
  });
  return {
    view,
    codeContext,
    formatting,
    canUndo,
    canRedo,
    level,
    line,
    command,
    jump,
    insert,
    floating,
    selected,
    options,
    hide,
  };
}
