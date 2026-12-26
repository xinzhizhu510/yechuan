import { get, post } from "@/api";
import type { Page } from "@/composables/useServerPagination";

export type { Page };
export type Scope = "internal" | "published";
export type State = "open" | "resolved";
export type Anchor = { start: number; end: number; quote: string };
export type Reply = {
  id: string;
  authorId: string;
  authorName: string;
  content: string;
  createdAt: string;
};
export type Thread = Reply & {
  scope: Scope;
  documentVersion: number;
  anchor: Anchor | null;
  state: State;
  version: number;
  replyCount: number;
  updatedAt: string;
  resolvedAt: string | null;
  resolvedById: string;
  resolvedByName: string;
};
export type Query = {
  page: number;
  pageSize: number;
  scope?: Scope;
  state?: State;
  documentVersion?: number;
};
type NewThread = Pick<Thread, "scope" | "documentVersion" | "content"> & {
  anchor?: Anchor | null;
};

function pageParams(query: Pick<Query, "page" | "pageSize">) {
  return new URLSearchParams({
    page: String(query.page),
    pageSize: String(query.pageSize),
  });
}

// 发起时绑定已保存的文档版本，后续操作只提交讨论本身的版本。
export function commentApi(bookId: string, docId: string, signal: AbortSignal) {
  const base = "/books/" + bookId + "/nodes/" + docId + "/comments";
  const path = (id: string) => base + "/" + id;
  return {
    list(query: Query) {
      const params = pageParams(query);
      if (query.scope) params.set("scope", query.scope);
      if (query.state) params.set("state", query.state);
      if (query.documentVersion !== undefined)
        params.set("documentVersion", String(query.documentVersion));
      return get<Page<Thread>>(base + "?" + params, signal);
    },
    detail: (id: string) => get<Thread>(path(id), signal),
    replies: (id: string, query: Pick<Query, "page" | "pageSize">) =>
      get<Page<Reply>>(path(id) + "/replies?" + pageParams(query), signal),
    create: (input: NewThread) => post<Thread>(base, input, signal),
    reply: (id: string, version: number, content: string) =>
      post<{ thread: Thread; reply: Reply }>(
        path(id) + "/replies",
        { version, content },
        signal,
      ),
    change: (id: string, version: number, action: "resolve" | "reopen") =>
      post<Thread>(path(id) + "/" + action, { version }, signal),
  };
}
