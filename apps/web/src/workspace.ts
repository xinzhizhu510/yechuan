import MarkdownIt from "markdown-it";
import { guideFooter } from "./guideNavigation.ts";
import mark from "markdown-it-mark";
import hljs from "highlight.js/lib/core";
import typescript from "highlight.js/lib/languages/typescript";
import javascript from "highlight.js/lib/languages/javascript";
import go from "highlight.js/lib/languages/go";
import python from "highlight.js/lib/languages/python";
import bash from "highlight.js/lib/languages/bash";
import json from "highlight.js/lib/languages/json";
import sql from "highlight.js/lib/languages/sql";
for (const [name, lang] of Object.entries({
  typescript,
  javascript,
  go,
  python,
  bash,
  json,
  sql,
}))
  hljs.registerLanguage(name, lang);
export interface Article {
  id: string;
  title: string;
  section: string;
  body: string;
}
export function highlightCode(text: string, lang: string) {
  return lang && hljs.getLanguage(lang)
    ? hljs.highlight(text, { language: lang, ignoreIllegals: true }).value
    : "";
}
const md = new MarkdownIt({
  html: false,
  highlight: highlightCode,
}).use(mark);

// 标记实际滚动边界，包括列表和引用内部。独立 HTML 保留原生横滚，
// 页面挂载时由公共 ScrollArea 接管，普通段落和标题保持自然换行。
md.renderer.rules.table_open = (tokens, i, options, _env, self) =>
  '<div data-md-scroll="table" class="max-w-full overflow-x-auto overscroll-x-contain" tabindex="0" role="region" aria-label="正文表格">' +
  self.renderToken(tokens, i, options);
md.renderer.rules.table_close = (tokens, i, options, _env, self) =>
  self.renderToken(tokens, i, options) + "</div>\n";
// Highlight.js 主题应用于 pre，避免 pre 和 code 产生两层滚动条。
for (const type of ["fence", "code_block"]) {
  const original = md.renderer.rules[type]!;
  md.renderer.rules[type] = (...args) =>
    original(...args).replace(
      /^<pre>/,
      '<pre data-md-scroll="code" class="hljs overflow-x-auto overscroll-x-contain" tabindex="0">',
    );
}

// 编辑、阅读及历史快照走同一套渲染规则。禁止 Markdown 触发任意站点或接口的图片请求。
const imageRule = md.renderer.rules.image!;
const asset = /^\/api\/books\/[a-f0-9]{32}\/assets\/([a-f0-9]{32})$/;
export interface GuestRender {
  documents: ReadonlySet<string>;
  allowDownload: boolean;
}
md.renderer.rules.image = (tokens, i, options, env, self) => {
  const src = tokens[i].attrGet("src") ?? "";
  const id = asset.exec(src)?.[1];
  if (!id) return md.utils.escapeHtml(tokens[i].content || "外部图片");
  // 分享页绝不通过当前团队 Cookie 加载图片，先在分享范围内授权，再绑定 Blob 地址。
  if (env?.guest)
    return (
      '<img data-guest-image="' +
      id +
      '" alt="' +
      md.utils.escapeHtml(tokens[i].content) +
      '">'
    );
  return imageRule(tokens, i, options, env, self);
};
const openLink = md.renderer.rules.link_open;
md.renderer.rules.link_open = (tokens, i, options, env, self) => {
  const t = tokens[i];
  const href = t.attrGet("href") ?? "";
  const guest: GuestRender | undefined = env?.guest;
  if (guest && !/^https?:\/\//i.test(href)) {
    const file = asset.exec(href)?.[1];
    const doc = /^#book\/[a-f0-9]{32}\/([a-f0-9]{32})$/.exec(href)?.[1];
    t.attrs = t.attrs?.filter(([name]) => name !== "href") ?? [];
    if (file && guest.allowDownload) {
      t.attrSet("href", "#attachment");
      t.attrSet("data-guest-file", file);
    } else if (doc && guest.documents.has(doc)) {
      t.attrSet("href", "#document");
      t.attrSet("data-guest-doc", doc);
    } else if (/^#heading-[0-9]+$/.test(href)) {
      t.attrSet("href", href);
      t.attrSet("data-guest-heading", href.slice(1));
    }
  } else if (/^(https?:|\/\/)/i.test(href)) {
    t.attrSet("rel", "noopener noreferrer");
    t.attrSet("target", "_blank");
  }
  return openLink
    ? openLink(tokens, i, options, env, self)
    : self.renderToken(tokens, i, options);
};

export type Heading = {
  id: string;
  label: string;
  level: number;
  line: number;
};
export type Block = {
  start: number;
  end: number;
  html: string;
  headingLevel?: number;
  code?: string;
  language?: string;
};

// 使用阅读页的同一个解析器检查结构。允许译文长度和标点改变，同时检查跨选区的行内格式。
function markdownLayout(body: string) {
  const lines = body
    .split(/\r\n?|\n/)
    .map((line) => line.match(/^[ \t]*/)?.[0] ?? "");
  const blocks = md
    .parse(body, {})
    .map((block) => [
      block.type,
      block.tag,
      block.map,
      block.markup,
      block.info,
      block.attrs,
      block.type === "inline"
        ? block.content.match(/^\[[ xX]\](?=\s)/)?.[0]
        : undefined,
      block.children
        ?.filter((part) => part.type !== "text")
        .map((part) => [
          part.type,
          part.markup,
          part.attrs,
          part.type === "code_inline" ? part.content : undefined,
        ]),
    ]);
  return JSON.stringify([lines, blocks]);
}

export function sameMarkdownLayout(before: string, after: string) {
  return markdownLayout(before) === markdownLayout(after);
}

export function render(body: string, guest?: GuestRender, scope = "") {
  const tokens = md.parse(body, {});
  // 取解析后的末段，避免代码块、引用和嵌套列表里的导航示例触发排版。
  const end = tokens.at(-1);
  const lastParagraph =
    end?.type === "paragraph_close" && end.level === 0
      ? (tokens.at(-2)?.content ?? "")
      : "";
  // 导入文档可能同时含独立标题和同名首行 H1。只省略重复的展示标题，保留原文、锚点和行号。
  const firstTitle =
    tokens[0]?.type === "heading_open" && tokens[0].tag === "h1"
      ? tokens[1].children
          ?.map((t) => t.content)
          .join("")
          .trim()
      : undefined;
  const headings: Heading[] = [];
  const blocks: Block[] = [];
  let start = 0;
  for (let i = 0; i < tokens.length; i++) {
    const t = tokens[i];
    if (t.type === "heading_open") {
      const id = "heading-" + i;
      // 分栏和版本弹窗共享原文的章节编号，但同一页面的 DOM id 必须唯一。
      t.attrSet("id", scope ? scope + "-" + id : id);
      t.attrSet("data-heading", id);
      headings.push({
        id,
        label: tokens[i + 1].content,
        level: Number(t.tag[1]),
        line: t.map![0] + 1,
      });
    }
    if (
      t.type === "inline" &&
      tokens[i - 2]?.type === "list_item_open" &&
      t.children?.[0]?.type === "text"
    ) {
      t.children[0].content = t.children[0].content.replace(
        /^\[([ xX])\] /,
        (_, x) => (x === " " ? "☐ " : "☑ "),
      );
    }
    if (t.level === 0 && t.nesting !== 1) {
      const first = tokens[start];
      const [from, to] = first.map ?? [0, 1];
      const html = md.renderer.render(tokens.slice(start, i + 1), md.options, {
        guest,
      });
      blocks.push({
        start: from + 1,
        end: to,
        html,
        ...(first.type === "heading_open"
          ? { headingLevel: Number(first.tag[1]) }
          : {}),
        ...(first.type === "fence" || first.type === "code_block"
          ? { code: first.content, language: first.info.trim().split(/\s+/)[0] }
          : {}),
      });
      start = i + 1;
    }
  }
  const words =
    tokens
      .map((t) => t.content)
      .join(" ")
      .match(/[\p{Script=Han}]|[a-z0-9_]+/giu)?.length ?? 0;
  return {
    html: blocks.map((b) => b.html).join(""),
    guide: guideFooter(lastParagraph, guest?.documents),
    firstTitle,
    headings,
    words,
    blocks,
  };
}
export type Content = ReturnType<typeof render>;
export function extractTitle(text: string) {
  const lines = text.split("\n");
  const t = md
    .parse(text, {})
    .find((t) => t.type === "heading_open" && t.tag === "h1" && t.level === 0);
  if (!t?.map) return;
  const [first, last] = t.map;
  const label = md
    .parse(lines.slice(first, last).join("\n"), {})[1]
    ?.children?.map((x) => x.content)
    .join("")
    .trim();
  if (!label || Array.from(label).length > 255) return;
  lines.splice(first, last - first + (lines[last] === "" ? 1 : 0));
  return { title: label, body: lines.join("\n") };
}
