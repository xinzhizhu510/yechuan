export type Format =
  | "paragraph"
  | "h1"
  | "h2"
  | "h3"
  | "h4"
  | "h5"
  | "h6"
  | "bold"
  | "italic"
  | "strike"
  | "code"
  | "mark"
  | "quote"
  | "bullet"
  | "ordered"
  | "task"
  | "link"
  | "image"
  | "table"
  | "mermaid"
  | "fence"
  | "rule";

// 与 CodeMirror 共用 UTF-16 偏移。一条命令只产生一次替换，选区指向替换后的全文。
function change(
  from: number,
  to: number,
  insert: string,
  start = 0,
  end = insert.length,
) {
  return { from, to, insert, anchor: from + start, head: from + end };
}

function backticks(content: string, minimum: number) {
  let size = minimum;
  for (const run of content.matchAll(/`+/g))
    size = Math.max(size, run[0].length + 1);
  return "`".repeat(size);
}

const inline = {
  bold: ["**", "粗体"],
  italic: ["*", "斜体"],
  strike: ["~~", "删除线"],
  mark: ["==", "高亮"],
  code: ["`", "代码"],
} as const;

function wrap(
  text: string,
  from: number,
  to: number,
  kind: keyof typeof inline,
) {
  const [symbol, fallback] = inline[kind];
  // Markdown 的强调、删除和高亮标记必须紧贴内容。
  if (kind !== "code") {
    while (from < to && /\s/.test(text[from])) from++;
    while (to > from && /\s/.test(text[to - 1])) to--;
  }
  const selected = text.slice(from, to);
  const content = selected || fallback;
  const marker = kind === "code" ? backticks(content, 1) : symbol;
  const pad =
    kind === "code" && (/^`|`$/.test(content) || /^ .* $/.test(content))
      ? " "
      : "";
  const left = marker + pad,
    right = pad + marker;
  const start = from - left.length;
  // 单星号不能误拆最外层粗体，三星号代表粗体和斜体叠加。
  const insideBold =
    kind === "italic" && text[start - 1] === "*" && text[start - 2] !== "*";
  if (
    start >= 0 &&
    !insideBold &&
    text.startsWith(left, start) &&
    text.startsWith(right, to)
  )
    return change(start, to + right.length, selected);
  // 用户也可以连同标记一并选中。
  if (
    selected.length > 2 * symbol.length &&
    selected.startsWith(symbol) &&
    selected.endsWith(symbol) &&
    !(
      kind === "italic" &&
      selected.startsWith("**") &&
      selected.endsWith("**")
    ) &&
    !(kind === "code" && selected.startsWith("``"))
  ) {
    return change(from, to, selected.slice(symbol.length, -symbol.length));
  }
  return change(
    from,
    to,
    left + content + right,
    left.length,
    left.length + content.length,
  );
}

const prefixes = {
  paragraph: "",
  h1: "# ",
  h2: "## ",
  h3: "### ",
  h4: "#### ",
  h5: "##### ",
  h6: "###### ",
  quote: "> ",
  bullet: "- ",
  ordered: "1. ",
  task: "- [ ] ",
};

function lineParts(line: string) {
  const [, indent, marker = ""] =
    /^([ \t]*)((?:#{1,6}|>|[-+*](?:[ \t]+\[[ xX]\])?|\d{1,9}[.)])[ \t]+)?/.exec(
      line,
    )!;
  const kind = !marker
    ? "paragraph"
    : marker.startsWith("#")
      ? "h" + marker.trim().length
      : marker.startsWith(">")
        ? "quote"
        : marker.includes("[")
          ? "task"
          : /^\d/.test(marker)
            ? "ordered"
            : "bullet";
  return { line, indent, marker, kind };
}

function lines(
  text: string,
  from: number,
  to: number,
  kind: keyof typeof prefixes,
) {
  // 选区恰好结束在下一行行首时，不改变下一行。
  const start = from === 0 ? 0 : text.lastIndexOf("\n", from - 1) + 1;
  const after = text.indexOf("\n", from < to ? to - 1 : to);
  const end = after < 0 ? text.length : after;
  const parts = text.slice(start, end).split("\n").map(lineParts);
  const toggle =
    parts.some((p) => p.line.trim()) &&
    parts.every((p) => !p.line.trim() || p.kind === kind);
  let number = 0;
  const result = parts.map(({ line, indent, marker, kind: current }) => {
    if (parts.length > 1 && !line.trim()) return line;
    const prefix = toggle
      ? ""
      : kind === "ordered"
        ? ++number + ". "
        : kind === "task" && current === "task"
          ? marker
          : prefixes[kind];
    return indent + prefix + line.slice(indent.length + marker.length);
  });
  const insert = result.join("\n");
  // 只改行首，保留正文中的光标或选区，空行插入时将光标移到标记之后。
  function mapOffset(offset: number, index: number) {
    const part = parts[index];
    const delta = result[index].length - part.line.length;
    return offset < part.indent.length
      ? offset
      : Math.max(offset, part.indent.length + part.marker.length) + delta;
  }
  const anchor = mapOffset(from - start, 0);
  const last = parts.length - 1;
  const head =
    insert.length -
    result[last].length +
    mapOffset(to - end + parts[last].line.length, last);
  return change(start, end, insert, anchor, head);
}

function link(
  from: number,
  to: number,
  selected: string,
  image: boolean,
  value?: string,
) {
  const label = (selected || (image ? "图片说明" : "链接文字")).replace(
    /([\\[\]])/g,
    "\\$1",
  );
  const url =
    value?.replace(/[()\s<>\\]/g, (ch) =>
      ch === "(" ? "%28" : ch === ")" ? "%29" : encodeURIComponent(ch),
    ) || "https://";
  const prefix = image ? "![" : "[";
  const insert = prefix + label + "](" + url + ")";
  const start = value ? prefix.length : insert.length - url.length - 1;
  return change(
    from,
    to,
    insert,
    start,
    start + (value ? label.length : url.length),
  );
}

export function format(
  text: string,
  from: number,
  to: number,
  kind: Format,
  value?: string,
) {
  if (kind in inline) return wrap(text, from, to, kind as keyof typeof inline);
  if (kind in prefixes)
    return lines(text, from, to, kind as keyof typeof prefixes);
  const selected = text.slice(from, to);
  if (kind === "link" || kind === "image")
    return link(from, to, selected, kind === "image", value);

  // 为独立块留空行，防止分隔线被解析成上一段的 Setext 标题。
  if (kind === "rule") from = to;
  const before = from === 0 ? "" : text[from - 1] === "\n" ? "\n" : "\n\n";
  const after = to === text.length || text[to] === "\n" ? "\n" : "\n\n";
  if (kind === "rule") {
    const insert = before + "---" + after;
    return change(from, to, insert, insert.length);
  }
  if (kind === "table") {
    const first = selected
      ? selected.replace(/\|/g, "\\|").replace(/\n/g, " ")
      : "列一";
    const insert =
      before +
      "| " +
      first +
      " | 列二 |\n| --- | --- |\n| 内容 | 内容 |" +
      after;
    return change(
      from,
      to,
      insert,
      before.length + 2,
      before.length + 2 + first.length,
    );
  }
  const diagram = kind === "mermaid";
  const code =
    selected ||
    (diagram
      ? "flowchart LR\n  A[提交草稿] --> B{审核通过？}\n  B -->|是| C[发布文档]\n  B -->|否| D[退回修改]"
      : "代码");
  const fence = backticks(code, 3);
  const language = diagram
    ? "mermaid"
    : value && /^[\w+-]+$/.test(value)
      ? value
      : "";
  const prefix = before + fence + language + "\n";
  const insert =
    prefix + code + (code.endsWith("\n") ? "" : "\n") + fence + after;
  return change(from, to, insert, prefix.length, prefix.length + code.length);
}
