import type { Book } from "@/api";
import type { Position } from "@/editor/mode";
import type { createCommentDrafts } from "@/comments/drafts";
export interface BookSession {
  role: Book["role"];
  archived: boolean;
  ids: string[];
  positions: Map<string, Position>;
  comments?: ReturnType<typeof createCommentDrafts>;
}
// 仅保存在当前标签页内存中。只记录文档标识、位置和本人未发送的输入，不缓存读取的文档。
const opened = new Map<string, Map<string, BookSession>>();
function matches(entry: BookSession, book: Book) {
  return (
    !book.deleted &&
    entry.role === book.role &&
    entry.archived === book.archived
  );
}
export function bookSession(scope: string, book: Book) {
  let group = opened.get(scope);
  if (!group) {
    group = new Map();
    opened.set(scope, group);
  }
  let retained = group.get(book.id);
  if (!retained || !matches(retained, book)) {
    retained = {
      ids: [],
      positions: new Map(),
      role: book.role,
      archived: book.archived,
    };
    group.set(book.id, retained);
  }
  return retained;
}
export function reconcileSessions(scope: string, books: Book[]) {
  const group = opened.get(scope);
  if (!group) return;
  const visible = new Map(books.map((book) => [book.id, book]));
  for (const [id, entry] of group) {
    const book = visible.get(id);
    if (!book || !matches(entry, book)) group.delete(id);
  }
}
export function clearSessions(scope?: string) {
  if (scope) opened.delete(scope);
  else opened.clear();
}
