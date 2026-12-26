export const filters = {
  kind: { all: "全部类型", doc: "文档", folder: "目录", book: "文集" },
  scope: {
    all: "全部内容",
    quick: "标题与路径",
    title: "仅标题",
    body: "仅正文",
    path: "上级路径",
  },
  source: { all: "全部版本", published: "已发布", draft: "草稿" },
  mode: {
    smart: "智能匹配",
    exact: "精确匹配",
    pinyin: "拼音匹配",
    fuzzy: "模糊匹配",
  },
} as const;
export const filterNames = {
  kind: "对象类型",
  scope: "搜索范围",
  source: "命中版本",
  mode: "匹配方式",
};
export type Filter = keyof typeof filters;
export const filterKeys = Object.keys(filters) as Filter[];
export type Criteria = { [K in Filter]: keyof (typeof filters)[K] };
export type Match = {
  mode: "exact" | "pinyin" | "fuzzy";
  highlights: string[] | null;
  source: "book" | "published" | "draft";
  version: number;
  field: "title" | "body" | "path";
  title: string;
  snippet: string;
  line: number;
};
export interface Hit {
  bookId: string;
  bookName: string;
  nodeId: string;
  kind: "book" | "folder" | "doc";
  title: string;
  path: string[];
  matches: Match[];
}
export type Jump = Pick<Hit, "kind" | "bookId" | "nodeId"> &
  Pick<Match, "source" | "version" | "line"> & { serial: number };
export type Condition = { text: string; bookId: string };
export type SmartFolder = Condition & {
  id: string;
  name: string;
  version: number;
};
export const conditionOf = ({ text, bookId }: Condition): Condition => ({
  text: text.trim(),
  bookId,
});
export const keyOf = (hit: Hit) => hit.bookId + "/" + hit.nodeId;
export const sourceLabel = { book: "文集", draft: "草稿", published: "已发布" };
export function searchState() {
  return {
    text: "",
    bookId: "",
    page: 1,
    pageSize: 20,
    selected: "",
    version: 0,
    scroll: 0,
    previewPosition: { key: "", top: 0 },
  };
}
export type SearchState = ReturnType<typeof searchState>;

// 只有引号外的完整指令才是筛选项，保留 C++、#、URL、排除项与短语原文。
export function parseSearch(text: string) {
  const values: Criteria = {
    kind: "all",
    scope: "all",
    source: "all",
    mode: "smart",
  };
  const tokens = text.match(/(?:[^\s"]+|"[^"]*(?:"|$))+/gu) ?? [];
  const words: string[] = [];
  for (const token of tokens) {
    const pair = /^(kind|scope|source|mode):([a-z]+)$/i.exec(token);
    if (pair) {
      const name = pair[1].toLowerCase() as Filter;
      const option = pair[2].toLowerCase();
      if (Object.hasOwn(filters[name], option)) {
        Object.assign(values, { [name]: option });
        continue;
      }
    }
    words.push(token);
  }
  return {
    q: words.join(" "),
    values,
    terms: words
      .filter((t) => t === "-" || !t.startsWith("-"))
      .map((t) => t.replaceAll('"', ""))
      .filter(Boolean),
  };
}
export function changeFilter(text: string, key: Filter, value: string) {
  const { q, values } = parseSearch(text);
  if (!Object.hasOwn(filters[key], value)) return text;
  Object.assign(values, { [key]: value });
  return [
    ...filterKeys
      .filter((k) => values[k] !== "all" && values[k] !== "smart")
      .map((k) => k + ":" + values[k]),
    q,
  ]
    .join(" ")
    .trim();
}
export function searchPath(params: Condition, page: number, pageSize: number) {
  const { q, values } = parseSearch(params.text);
  if (!q) return "";
  const query = new URLSearchParams({
    q,
    page: String(page),
    pageSize: String(pageSize),
  });
  if (params.bookId) query.set("bookId", params.bookId);
  for (const k of filterKeys) if (values[k] !== "all") query.set(k, values[k]);
  return "/search?" + query.toString();
}
// 内容由 Vue 作为文本插值输出。只标亮字面命中，绝不将搜索词或服务端摘要当成 HTML。
export function segments(text: string, terms: string[]) {
  const literals = [...new Set(terms.filter(Boolean))].sort(
    (a, b) => b.length - a.length,
  );
  if (!literals.length) return [text];
  const escape = (v: string) => v.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  return text.split(
    new RegExp("(" + literals.map(escape).join("|") + ")", "giu"),
  );
}
export function rememberQuery(list: Condition[], query: Condition, limit = 12) {
  const text = query.text.trim();
  if (!parseSearch(text).q) return list;
  return [
    { text, bookId: query.bookId },
    ...list.filter((i) => i.text !== text || i.bookId !== query.bookId),
  ].slice(0, limit);
}
export function sameQuery(a: Condition, b: Condition) {
  return a.text.trim() === b.text.trim() && a.bookId === b.bookId;
}
