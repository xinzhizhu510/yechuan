import hljs from "highlight.js/lib/common";
import dart from "highlight.js/lib/languages/dart";
import dockerfile from "highlight.js/lib/languages/dockerfile";
import nginx from "highlight.js/lib/languages/nginx";
import powershell from "highlight.js/lib/languages/powershell";

// 阅读与即时编辑共用常用语言包。Vue 复用 XML 对模板、脚本和样式的分段高亮。
for (const [name, define] of Object.entries({
  dart,
  dockerfile,
  nginx,
  powershell,
}))
  hljs.registerLanguage(name, define);
hljs.registerAliases("vue", { languageName: "xml" });
hljs.registerAliases("babel", { languageName: "javascript" });
hljs.registerAliases(["mysql", "sqlite", "pgsql", "postgres", "postgresql"], {
  languageName: "sql",
});

const labels = new Map([
  ["vue", "Vue"],
  ["jsx", "JSX"],
  ["tsx", "TSX"],
  ["html", "HTML"],
  ["xml", "XML"],
  ["svg", "SVG"],
  ["toml", "TOML"],
  ["ini", "INI"],
  ["php", "PHP"],
  ["python-repl", "Python REPL"],
  ["mysql", "MySQL"],
  ["sqlite", "SQLite"],
  ["shell", "Shell"],
  ["text", "纯文本"],
  ["txt", "纯文本"],
  ["plaintext", "纯文本"],
]);

export function codeLanguageLabel(language = "") {
  const id = language.toLowerCase();
  if (!id) return "代码";
  return labels.get(id) ?? hljs.getLanguage(id)?.name ?? language;
}

// 菜单沿用实际注册的语言，常用别名同时保留为独立的围栏标记。
export const codeLanguages = [
  ...new Set([
    "plaintext",
    "typescript",
    "javascript",
    "vue",
    "go",
    "python",
    "java",
    "sql",
    "json",
    "html",
    "css",
    "bash",
    "yaml",
    ...hljs.listLanguages(),
    "jsx",
    "tsx",
    "toml",
    "mysql",
  ]),
].map((id) => ({ id, label: codeLanguageLabel(id) }));

export const maxHighlightLength = 64 * 1024;

export function highlightCode(text: string, language: string) {
  // 只按围栏声明分词，未知或超长代码由 Markdown 转义原文，避免同步猜测阻塞编辑。
  if (!language || text.length > maxHighlightLength) return "";
  // shell 通常标注可执行脚本。console 和 shellsession 保留带提示符的会话语法。
  const id = language.toLowerCase() === "shell" ? "bash" : language;
  return hljs.getLanguage(id)
    ? hljs.highlight(text, { language: id, ignoreIllegals: true }).value
    : "";
}
