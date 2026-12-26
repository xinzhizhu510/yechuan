import type { Plugin } from "prettier";

export type FormatRequest = {
  language: string;
  source: string;
  cursor: number;
};
export type FormatResult =
  { formatted: string; cursorOffset: number } | { error: string };

const invalid = {
  error: "代码语法有误，未修改原文。请检查括号、引号和分隔符。",
};
const tooLarge = { error: "格式化后会超过文档大小限制，已保留原文。" };

// 仅用解析器校验结构，输出始终取自原文。旧文档可能在网址中把下划线写成 \_。
// 即使包含重复键、超长整数或科学计数法，也不经过数值转换再序列化。
function formatObject(
  source: string,
  cursor: number,
): FormatResult | undefined {
  if (!/^\s*[\[{]/.test(source)) return;
  try {
    JSON.parse(source.replace(/\\\\|\\_/g, (m) => (m === "\\_" ? "_" : m)));
  } catch {
    return;
  }
  const tokens = /"(?:[^"\\]|\\[\s\S])*"|[{}[\],:]|[^\s{}[\],:"]+/g;
  let depth = 0,
    previous = "",
    text = "",
    cursorOffset = -1;
  for (const token of source.matchAll(tokens)) {
    const value = token[0];
    const open = previous === "{" || previous === "[";
    const close = value === "}" || value === "]";
    if (close) depth--;
    if (previous === "," || open !== close) text += "\n" + "  ".repeat(depth);
    else if (previous === ":") text += " ";
    if (cursorOffset < 0 && cursor <= token.index + value.length)
      cursorOffset = text.length + Math.max(0, cursor - token.index);
    text += value;
    if (text.length > 1 << 20) return tooLarge;
    if (value === "{" || value === "[") depth++;
    previous = value;
  }
  return {
    formatted: text,
    cursorOffset: cursorOffset < 0 ? text.length : cursorOffset,
  };
}

async function parserFor(
  language: string,
): Promise<{ parser: string; plugins: Plugin[] } | undefined> {
  switch (language) {
    case "javascript":
    case "js":
    case "jsx":
    case "mjs":
    case "cjs":
    case "babel":
    case "typescript":
    case "ts":
    case "tsx":
    case "mts":
    case "cts":
    case "json5":
    case "jsonc":
      return {
        parser: language.startsWith("json")
          ? language
          : ["typescript", "tsx", "ts", "mts", "cts"].includes(language)
            ? "babel-ts"
            : "babel",
        plugins: await Promise.all([
          import("prettier/plugins/babel"),
          import("prettier/plugins/estree"),
        ]),
      };
    case "html":
    case "vue":
      return {
        parser: language,
        plugins: [await import("prettier/plugins/html")],
      };
    case "css":
    case "less":
    case "scss":
      return {
        parser: language,
        plugins: [await import("prettier/plugins/postcss")],
      };
    case "yaml":
    case "yml":
      return {
        parser: "yaml",
        plugins: [await import("prettier/plugins/yaml")],
      };
    case "graphql":
    case "gql":
      return {
        parser: "graphql",
        plugins: [await import("prettier/plugins/graphql")],
      };
  }
}

async function format({
  language,
  source,
  cursor,
}: FormatRequest): Promise<FormatResult> {
  if (!source.trim()) return { error: "代码块为空，请先输入代码。" };
  const object = formatObject(source, cursor);
  if (object) return object;
  if (language === "json") return invalid;
  if (!language)
    return { error: "请在代码块开头标注语言，例如 js、ts 或 json。" };
  const options = await parserFor(language);
  if (!options)
    return {
      error:
        "暂不支持这种语言。可格式化 JSON、JS、TS、HTML、Vue、CSS、YAML 和 GraphQL。",
    };
  const { formatWithCursor } = await import("prettier/standalone");
  try {
    const result = await formatWithCursor(source, {
      ...options,
      cursorOffset: cursor,
      tabWidth: 2,
      quoteProps: "preserve",
      embeddedLanguageFormatting: "off",
      endOfLine: "lf",
    });
    // 结束围栏前的换行已留在替换范围外。
    return {
      formatted: result.formatted.replace(/\n$/, ""),
      cursorOffset: result.cursorOffset,
    };
  } catch {
    // 解析器错误常带原文片段，不将它们显示给用户或写入日志。
    return invalid;
  }
}

self.onmessage = async (event: MessageEvent<FormatRequest>) => {
  try {
    self.postMessage(await format(event.data));
  } catch {
    self.postMessage({ error: "代码格式化工具加载失败，请刷新后重试。" });
  }
};
