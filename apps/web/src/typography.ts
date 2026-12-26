// 阅读页和 CodeMirror 都以用户当前字号为基准。段距与行高分开，避免在标题两端叠加留白。
export const bodyLeading = "1.65";
export const codeType = { fontSize: "0.875em", lineHeight: "1.55" };
const gaps = {
  paragraph: 0.8125,
  section: 1.625,
  subheading: 1.25,
  afterTitle: 1,
  afterHeading: 0.625,
};

export function blockGap(previous?: number, current?: number) {
  if (previous === 1) return "afterTitle";
  if (previous) return "afterHeading";
  if (current) return current <= 2 ? "section" : "subheading";
  return "paragraph";
}

// 每一级都使用相同的标题参数，避免中英文长标题换行时行距过窄。
const headings = [
  { size: 1.875, leading: 1.35, weight: 700 },
  { size: 1.375, leading: 1.4, weight: 700 },
  { size: 1.1875, leading: 1.45, weight: 600 },
  { size: 1.0625, leading: 1.5, weight: 600 },
  { size: 1, leading: 1.5, weight: 600 },
  { size: 0.9375, leading: 1.5, weight: 600 },
];

const css = {
  lineHeight: bodyLeading,
  ...Object.fromEntries(
    headings.map(({ size, leading, weight }, index) => [
      `h${index + 1}, .cm-md-heading[aria-level="${index + 1}"]`,
      {
        "--md-heading-size": String(size),
        "--md-heading-after":
          (index === 0 ? gaps.afterTitle : gaps.afterHeading) / size + "em",
        fontSize: size + "em",
        lineHeight: String(leading),
        fontWeight: String(weight),
        textWrapStyle: "balance",
        color: "var(--tw-prose-headings)",
      },
    ]),
  ),
  "h1 strong, h2 strong, h3 strong, .cm-md-heading strong": {
    fontWeight: "inherit",
  },
  ...Object.fromEntries(
    Object.entries(gaps).map(([name, size]) => [
      `[data-md-gap="${name}"]`,
      { "--md-gap": size + "em" },
    ]),
  ),
  // 顶层块的间距只算一次，嵌套段落和列表保留各自的层次。
  "[data-line][data-md-gap]": { marginTop: "var(--md-gap)" },
  p: { marginTop: "0.625em", marginBottom: "0.625em" },
  "ol, ul": { paddingInlineStart: "1.5em", marginBlock: "0.375em" },
  "ol > li, ul > li": {
    paddingInlineStart: "0.125em",
    marginBlock: "0.1875em",
  },
  "li > ul, li > ol": { marginBlock: "0.1875em" },
  "ul > li::marker": { color: "var(--muted-foreground)" },
  ".md-block > :first-child, blockquote > :first-child, li > :first-child, li:first-child":
    {
      marginTop: "0",
    },
  ".md-block > :last-child, blockquote > :last-child, li > :last-child, li:last-child":
    {
      marginBottom: "0",
    },
  blockquote: {
    fontWeight: "400",
    fontStyle: "normal",
    color: "var(--muted-foreground)",
    borderInlineStartWidth: "0.1875em",
    paddingInlineStart: "0.875em",
  },
  "blockquote p:first-of-type::before": { content: "none" },
  "blockquote p:last-of-type::after": { content: "none" },
  "code::before": { content: "none" },
  "code::after": { content: "none" },
  ":not(pre) > code": {
    fontWeight: "500",
    fontFamily: "var(--font-mono)",
    backgroundColor: "var(--muted)",
    padding: "0.1em 0.32em",
    borderRadius: "var(--radius-sm)",
    boxDecorationBreak: "clone",
  },
  pre: codeType,
  table: { lineHeight: "1.55", marginTop: "0", marginBottom: "0" },
  img: { marginTop: "0", marginBottom: "0" },
  "p > img:not(:only-child)": { marginBlock: "0.5em" },
  a: { textUnderlineOffset: "0.18em" },
};

// 通过 Tailwind Typography 扩展正文主题，沿用 prose-neutral 和深色模式的颜色。
export default { theme: { extend: { typography: { DEFAULT: { css } } } } };
