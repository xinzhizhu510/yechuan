import {
  mkdirSync,
  readFileSync,
  readdirSync,
  writeFileSync,
  statSync,
  realpathSync,
} from "node:fs";
import { dirname, join, relative, resolve } from "node:path";
import assert from "node:assert/strict";
import MarkdownIt from "markdown-it";
import { pack } from "./zip.mjs";

const md = new MarkdownIt();
const root = "docs/guide";
const dest = "output/release";
const version = JSON.parse(readFileSync("package.json", "utf8")).version;
const chapters = readdirSync(root)
  .filter((n) => /^\d\d-[a-z-]+\.md$/.test(n))
  .sort();
assert.deepEqual(
  chapters.map((f) => Number(f.slice(0, 2))),
  Array.from({ length: 13 }, (_, i) => i + 1),
  "请检查手册章节编号",
);
const pages = [
  root + "/README.md",
  "docs/install.md",
  ...chapters.map((n) => join(root, n)),
];
const sources = pages.map((file) => readFileSync(file, "utf8"));
const titles = sources.map((source, i) => {
  const title = source.match(/^# (.+)$/m)?.[1].trim();
  assert.ok(title && title.length < 120, pages[i]);
  return title;
});
assert.equal(new Set(titles).size, titles.length, "手册章节标题重复");

// ZIP 保留可独立阅读的 Markdown 链接。离线版用同一顺序生成页内跳转，
// 同时核对原文章末的目标，防止调序或改名后仍指向旧章节。
function chapterFooter(index) {
  const markdown = [];
  const links = [];
  function link(target, label, slot) {
    const title = target === 0 ? label : label + " · " + titles[target];
    const href = relative(dirname(pages[index]), pages[target]);
    markdown.push(`[${title}](${href})`);
    const extra =
      target === 0
        ? ""
        : `<span> · ${md.utils.escapeHtml(titles[target])}</span>`;
    links.push(
      `<a class="${slot}" href="#p${target}" aria-label="${md.utils.escapeHtml(title)}">${label}${extra}</a>`,
    );
  }
  if (index > 1) link(index - 1, "上一篇", "previous");
  link(0, "返回手册", "home");
  if (index + 1 < pages.length) link(index + 1, "下一篇", "next");
  return {
    source: markdown.join(" · "),
    html: `<nav class="chapters" aria-label="手册章节导航">${links.join("")}</nav>`,
  };
}
const files = new Map(),
  items = [],
  sections = [],
  links = [];
const localPath = (file, href) => {
  const path = decodeURIComponent(href.split(/[?#]/)[0]);
  if (!path || /^(?:https?:|mailto:)/i.test(href)) return null;
  const target = join(dirname(file), path);
  assert.ok(
    realpathSync(target).startsWith(resolve(".") + "/"),
    file + " 引用了仓库外文件",
  );
  return target;
};
// 只处理文档链接，不改写示例中的代码片段。
const absolute = (path) =>
  "https://github.com/xinzhizhu510/yechuan/blob/main/" + path;
function validate(file, s) {
  for (const tok of md.parse(s, {}))
    for (const child of tok.children || []) {
      const href = child.attrGet("href") || child.attrGet("src");
      if (href) localPath(file, href);
    }
}
for (const file of [
  "README.md",
  "AGENTS.md",
  "CONTRIBUTING.md",
  "SECURITY.md",
  "CHANGELOG.md",
  "docs/reference.md",
  "docs/ui.md",
  "docs/docker.md",
  "docs/frontend-api.md",
]) {
  validate(file, readFileSync(file, "utf8"));
}
for (const [i, file] of pages.entries()) {
  const source = sources[i];
  validate(file, source);
  const title = titles[i];
  const path = relative("docs", file);
  const content = source.replace(
    /(\]\()([^) \n]+)(\))/g,
    (m, start, url, end) => {
      const target = localPath(file, url);
      if (!target || pages.includes(target)) return m;
      if (/^docs\/guide\/images\/[a-z0-9-]+\.png$/.test(target)) {
        assert.ok(statSync(target).size <= 5 * 1024 * 1024);
        files.set(relative("docs", target), readFileSync(target));
        return m;
      }
      return (
        start + absolute(target) + url.slice(url.split(/[?#]/)[0].length) + end
      );
    },
  );
  files.set(path, Buffer.from(content));
  items.push({ kind: "doc", title, path, parent: -1 });
  const footer = i ? chapterFooter(i) : null;
  if (footer)
    assert.ok(
      content.trimEnd().endsWith("\n\n" + footer.source),
      file + " 章末导航与目录不符",
    );
  const body = md
    .render(
      footer ? content.trimEnd().slice(0, -footer.source.length) : content,
    )
    .replace(/(href|src)="([^"]+)"/g, (m, k, u) => {
      const target = localPath(file, u);
      if (!target) return m;
      if (k === "href") {
        assert.ok(pages.includes(target));
        return 'href="#p' + pages.indexOf(target) + '"';
      }
      const bytes = files.get(relative("docs", target));
      assert.ok(bytes, file + " 图片失效");
      return 'src="data:image/png;base64,' + bytes.toString("base64") + '"';
    });
  const label = i < 2 ? "" : String(i - 1).padStart(2, "0") + " ";
  links.push(
    '<a href="#p' + i + '">' + label + md.utils.escapeHtml(title) + "</a>",
  );
  sections.push(
    '<article id="p' +
      i +
      '">' +
      body +
      (footer?.html ?? '<a class="top" href="#menu">回到目录 ↑</a>') +
      "</article>",
  );
}
const manifest = {
  format: "yechuan",
  version: 1,
  name: "页川使用手册",
  description: "页川 v" + version + " · 安装与使用指南",
  items,
};
const zip = pack([
  ["yechuan.json", JSON.stringify(manifest, null, 2)],
  ...files,
]);
assert.ok(zip.length < 32 * 1024 * 1024);
mkdirSync(dest, { recursive: true });
writeFileSync(join(dest, "yechuan-guide.zip"), zip);
const css = readFileSync("packaging/guide.css", "utf8");
const icon = readFileSync("apps/web/public/yechuan.svg").toString("base64");
const html = `<!doctype html>
<html lang="zh-CN">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>页川使用手册 · v${version}</title><style>${css}</style></head>
<body>
<aside id="menu"><div class="brand"><img alt="" width="32" src="data:image/svg+xml;base64,${icon}">页川 <small>v${version}</small></div><nav aria-label="手册目录">${links.join("")}</nav></aside>
<main>${sections.join("\n")}<footer>汇万千文字，成知识之川。</footer></main></body></html>`;
writeFileSync(join(dest, "yechuan-guide.html"), html);
console.log(
  items.length +
    " 篇文章，" +
    (files.size - items.length) +
    " 张插图。手册输出至 " +
    dest,
);
