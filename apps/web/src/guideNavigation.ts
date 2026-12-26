import type { Entry } from "./library/model";

type Chapter = Pick<Entry, "id" | "title" | "parentId" | "kind"> &
  Partial<Pick<Entry, "position" | "deleted">>;

export type ChapterContext = {
  currentId: string;
  items: readonly Chapter[];
  // 分享页只传可见目录，不接收或生成工作台地址。
  bookId?: string;
};

// 只识别手册末尾独占一段的站内导航。早期导入包没有“上一篇”。
export function guideFooter(paragraph: string, visible?: ReadonlySet<string>) {
  const home = /\[返回手册\]\(#book\/([a-f0-9]{32})\/([a-f0-9]{32})\)/.exec(
    paragraph,
  );
  if (!home || (visible && !visible.has(home[2]))) return;
  const [before, after, ...rest] = paragraph.split(home[0]);
  if (rest.length) return;
  const prev =
    /^\[上一篇 · [^\]\n]+\]\(#book\/([a-f0-9]{32})\/[a-f0-9]{32}\) · $/;
  const next =
    /^ · \[下一篇 · [^\]\n]+\]\(#book\/([a-f0-9]{32})\/[a-f0-9]{32}\)$/;
  if (before && prev.exec(before)?.[1] !== home[1]) return;
  if (after && next.exec(after)?.[1] !== home[1]) return;
  return { homeId: home[2], bookId: visible ? undefined : home[1] };
}

export function chapterNavigation(
  footer: ReturnType<typeof guideFooter>,
  context?: ChapterContext,
) {
  if (!context || !footer || footer.bookId !== context.bookId) return;
  const { homeId } = footer;
  const { items, currentId, bookId } = context;

  // 使用当前有权查看的同级目录，重命名、调序和撤下都不依赖旧链接里的标题。
  const home = items.find(
    (item) => item.id === homeId && item.kind === "doc" && !item.deleted,
  );
  if (!home || currentId === homeId) return;
  const chapters = items.filter(
    (item) =>
      item.parentId === home.parentId &&
      item.kind === "doc" &&
      !item.deleted &&
      item.id !== home.id,
  );
  // 工作区按 position、id 排序；分享接口已按目录顺序返回，不再按 id 重排。
  if (bookId)
    chapters.sort(
      (a, b) =>
        (a.position ?? 0) - (b.position ?? 0) || a.id.localeCompare(b.id),
    );
  const index = chapters.findIndex((item) => item.id === currentId);
  if (index < 0) return;
  function link(item: Chapter) {
    return {
      title: item.title,
      href: bookId ? `#book/${bookId}/${item.id}` : "#document",
      guestId: bookId ? undefined : item.id,
    };
  }
  return {
    previous: index > 0 ? link(chapters[index - 1]) : undefined,
    home: link(home),
    next: index < chapters.length - 1 ? link(chapters[index + 1]) : undefined,
  };
}
