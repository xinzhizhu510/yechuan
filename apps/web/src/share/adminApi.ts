import { get, post, type Book } from "@/api";
import type { Page } from "@/composables/useServerPagination";

export const accessNames = {
  password: "密码访问",
  members: "指定成员",
  public: "公开访问",
};
export type Access = keyof typeof accessNames;
export type ShareTarget = { id: string; title: string; published: number };
export interface ShareInput {
  nodeId: string;
  expectedPublished?: number;
  mode: Access;
  fixed: boolean;
  memberNames: string[];
  allowCopy: boolean;
  allowDownload: boolean;
  allowExport: boolean;
  expiresAt: string | null;
  maxVisits: number;
}
export type ShareResult = { id: string; token: string };
export const states = {
  active: ["生效中", "success"],
  expired: ["已过期", "neutral"],
  exhausted: ["次数用尽", "warning"],
  revoked: ["已撤销", "neutral"],
  unavailable: ["不可用", "danger"],
} as const;
export type Share = ShareInput &
  ShareResult & {
    title: string;
    version: number;
    visits: number;
    createdAt: string;
    creator: string;
    status: keyof typeof states;
  };
export type Visit = { visitor: string; createdAt: string };
const path = (book: string) => "/books/" + book + "/shares";
export const shareApi = {
  path,
  visitsPath: (book: string, id: string) => path(book) + "/" + id + "/visits",
  page: <T>(url: string, signal: AbortSignal) => get<Page<T>>(url, signal),
  create: (
    book: string,
    data: ShareInput & { password: string },
    signal: AbortSignal,
  ) => post<ShareResult>(path(book), data, signal),
  revoke: (book: string, id: string, signal: AbortSignal) =>
    post<{ id: string }>(path(book) + "/" + id + "/revoke", {}, signal),
};
export function canManageShares(book?: Book) {
  return (
    !!book && !book.deleted && (book.role === "owner" || book.role === "admin")
  );
}
export function linkFor(token: string) {
  return location.origin + location.pathname + "#share/" + token;
}
export function dateLabel(iso: string | null) {
  return iso
    ? new Date(iso).toLocaleString("zh-CN", { hour12: false })
    : "长期有效";
}
export function versionLabel(row: Share) {
  return row.fixed
    ? row.nodeId
      ? "固定 v" + row.version
      : "固定快照"
    : "最新发布版";
}
