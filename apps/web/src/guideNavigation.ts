import type { Entry } from "./library/model";

type Chapter = Pick<Entry, "id" | "title" | "parentId" | "kind"> &
  Partial<Pick<Entry, "position" | "deleted">>;

export type ChapterContext = {
  currentId: string;
  items: readonly Chapter[];
  // 分享页只传可见目录，不接收或生成工作台地址。
  bookId?: string;
};

// 仅接受末段完整的导航序列。相邻标题里也可能有“ · ”，不能直接按分隔符拆开。
export function guideFooter(paragraph: string, visible?: ReadonlySet<string>) {
  if (!paragraph.startsWith("[")) return;
  const links = Array.from(
    paragraph.matchAll(
      /\[([^\[\]\n]+)\]\(#book\/([a-f0-9]{32})\/([a-f0-9]{32})\)/g,
    ),
    ([raw, label, book, id]) => ({ raw, label, book, id }),
  );
  if (
    !links.length ||
    links.length > 4 ||
    links.map((link) => link.raw).join(" · ") !== paragraph ||
    links.some((link) => link.book !== links[0].book)
  )
    return;

  const previous = /^上一篇(?: · .+)?$/.test(links[0].label);
  const next = /^下一篇(?: · .+)?$/.test(links[links.length - 1].label);
  if (previous) links.shift();
  if (next) links.pop();
  const [home, index] = links;
  if (
    !home ||
    (home.label !== "返回手册" && home.label !== "阅读指南") ||
    (visible && !visible.has(home.id)) ||
    links.length > 2 ||
    (index && (index.label !== "全部功能" || index.id === home.id))
  )
    return;

  return {
    homeId: home.id,
    homeLabel: home.label,
    indexId:
      index && (!visible || visible.has(index.id)) ? index.id : undefined,
    // 旧手册即便只有“返回手册”也按目录补齐前后篇。索引页只保留原来的导航入口。
    adjacent: previous || next || home.label === "返回手册",
    bookId: visible ? undefined : home.book,
  };
}

export function chapterNavigation(
  footer: ReturnType<typeof guideFooter>,
  context?: ChapterContext,
) {
  if (!context || !footer || footer.bookId !== context.bookId) return;
  const { homeId, homeLabel, indexId, adjacent } = footer;
  const { items, currentId, bookId } = context;

  const docs = items.filter((item) => item.kind === "doc" && !item.deleted);
  const home = docs.find((item) => item.id === homeId);
  const current = docs.find((item) => item.id === currentId);
  const directory = indexId && docs.find((item) => item.id === indexId);
  if (!home || !current || currentId === homeId || currentId === indexId)
    return;
  // 指南和总目录可以位于文集根层，前后篇只在当前文档可见的同级章节之间切换。
  const chapters = adjacent
    ? docs.filter(
        (item) =>
          item.parentId === current.parentId &&
          item.id !== homeId &&
          item.id !== indexId,
      )
    : [];
  // 工作区按 position、id 排序；分享接口已按目录顺序返回，不再按 id 重排。
  if (bookId)
    chapters.sort(
      (a, b) =>
        (a.position ?? 0) - (b.position ?? 0) || a.id.localeCompare(b.id),
    );
  const index = chapters.findIndex((item) => item.id === currentId);
  function link(item: Chapter) {
    return {
      title: item.title,
      href: bookId ? `#book/${bookId}/${item.id}` : "#document",
      guestId: bookId ? undefined : item.id,
    };
  }
  return {
    previous: index > 0 ? link(chapters[index - 1]) : undefined,
    home: { ...link(home), label: homeLabel },
    directory: directory ? link(directory) : undefined,
    next: index < chapters.length - 1 ? link(chapters[index + 1]) : undefined,
  };
}
