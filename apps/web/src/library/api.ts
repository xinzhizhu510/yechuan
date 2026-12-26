import { get, post } from "@/api";
import type { Command, Document, Entry, Revision } from "./model";

type Draft = Pick<Document, "version" | "title" | "body">;
export type NodeFields = Partial<
  Pick<Document, "title" | "body" | "starred" | "parentId">
> & { targetVersion?: number };
type Mutation = {
  action: Exclude<Command, "rename" | "doc" | "folder"> | "save";
  version: number;
} & NodeFields;

// 将接口和请求生命周期绑定到当前文集。退出工作区或关闭版本窗口时取消对应请求。
export function nodeApi(bookId: string, signal: AbortSignal) {
  const base = "/books/" + bookId + "/nodes";
  const path = (id: string) => base + "/" + id;
  return {
    list: () => get<Entry[]>(base, signal),
    read: (id: string, version?: number) =>
      get<Document>(
        path(id) + (version === undefined ? "" : "?version=" + version),
        signal,
      ),
    history: (id: string) => get<Revision[]>(path(id) + "/history", signal),
    create: (node: Pick<Document, "kind" | "title" | "parentId" | "body">) =>
      post<{ id: string }>(base, node, signal),
    change: (id: string, input: Mutation) =>
      post<{ id: string }>(path(id), input, signal),
    revert: (id: string, version: number, targetVersion: number) =>
      post<{ id: string; version: number }>(
        path(id),
        { action: "revert", version, targetVersion },
        signal,
      ),
    save: (id: string, draft: Draft) =>
      post<{ id: string; version: number }>(
        path(id),
        { ...draft, action: "save" },
        signal,
      ),
  };
}
