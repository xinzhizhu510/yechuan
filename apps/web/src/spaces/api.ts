import { get, post } from "@/api";
import type { Page } from "@/composables/useServerPagination";

export const roleNames = {
  owner: "所有者",
  admin: "管理员",
  member: "成员",
} as const;
export type Role = keyof typeof roleNames;
export const statusNames = {
  active: "正常",
  suspended: "已停用",
  dissolved: "已解散",
  pending: "待处理",
  expired: "已过期",
  revoked: "已撤销",
  full: "已用完",
  declined: "已拒绝",
  cancelled: "已取消",
  approved: "已通过",
  rejected: "已驳回",
  withdrawn: "已撤回",
  accepted: "已接收",
} as const;
export type Status = keyof typeof statusNames;
export const kinds = {
  target: "定向邀请",
  review: "持码申请",
  direct: "单次直接加入",
} as const;
export interface Space {
  id: string;
  name: string;
  personal: boolean;
  code: string;
  role: Role;
  status: "active" | "suspended" | "dissolved";
  canCreate: boolean;
  allowShare: boolean;
  allowExport: boolean;
  pinned: boolean;
  isDefault: boolean;
  joinedAt: string;
  description: string;
  icon: string;
  defaultCreate: boolean;
  allowCodes: boolean;
  externalEnabled: boolean;
  restoreRequested: boolean;
  version: number;
}
export interface Directory {
  items: Space[];
  canCreateTeam: boolean;
  allowExternal: boolean;
  pending: number;
}
export interface Stats {
  members: number;
  books: number;
  bytes: number;
  quota: number;
  shares: number;
  pendingBooks: number;
  imports: number;
  review: number;
}
export type Member = Pick<
  Space,
  "id" | "name" | "role" | "canCreate" | "joinedAt" | "version"
> & {
  nickname: string;
  books: number;
  disabled: boolean;
  status: "active" | "suspended";
};
interface Entry {
  id: string;
  spaceId: string;
  spaceName: string;
  spaceCode: string;
  status: Status;
  createdAt: string;
}
export interface Invite extends Entry {
  inviter: string;
  kind: keyof typeof kinds;
  expiresAt: string;
  seats: number;
  used: number;
}
export interface Application extends Entry {
  userId: string;
  name: string;
  nickname: string;
  reason: string;
}
export interface Asset {
  id: string;
  ownerId: string;
  ownerName: string;
  name: string;
  archived: boolean;
  deleted: boolean;
  version: number;
  pending: boolean;
  shares: number;
  imports: number;
  review: number;
}
export interface Transfer {
  id: string;
  kind: "owner" | "books";
  targetId: string;
  targetName: string;
  actorId: string;
  actorName: string;
  reason: string;
  books: number;
  status: Status;
  expiresAt: string;
  createdAt: string;
}
export interface Audit {
  id: string;
  actorName: string;
  action: string;
  targetId: string;
  createdAt: string;
}
export type Managed = Pick<
  Space,
  "id" | "name" | "code" | "status" | "restoreRequested" | "version"
> & {
  ownerId: string;
  ownerName: string;
  ownerDisabled: boolean;
  members: number;
  bytes: number;
  quota: number;
  dissolvedAt: string;
};
export interface CopyInput {
  targetSpaceId: string;
  name: string;
  mode: "latest" | "published";
}
export interface Estimate {
  token: string;
  documents: number;
  attachments: number;
  bytes: number;
  missingLinks: number;
}

export const spacePath = (id: string) => "/spaces/" + id;
export const spacesApi = {
  list: (signal: AbortSignal) => get<Directory>("/spaces", signal),
  page: <T>(path: string, signal: AbortSignal) => get<Page<T>>(path, signal),
  summary: (id: string, signal: AbortSignal) =>
    get<Stats>(spacePath(id) + "/summary", signal),
  create: (data: object, signal: AbortSignal) =>
    post<{ id: string }>("/spaces", data, signal),
  preview: (code: string, signal: AbortSignal) =>
    post<Invite>("/space-invites/preview", { code }, signal),
  invite: (id: string, data: object, signal: AbortSignal) =>
    post<{ code: string }>(spacePath(id) + "/invites", data, signal),
  join: (
    data: { code?: string; inviteId?: string; reason?: string },
    signal: AbortSignal,
  ) =>
    post<{ id: string; status: "active" | "pending" }>(
      "/space-invites/join",
      data,
      signal,
    ),
  previewCopy: (id: string, data: CopyInput, signal: AbortSignal) =>
    post<Estimate>("/books/" + id + "/copy-to-space", data, signal),
  copy: (
    id: string,
    data: CopyInput & { token: string },
    signal: AbortSignal,
  ) => post<{ id: string }>("/books/" + id + "/copy-to-space", data, signal),
  update: (id: string, path: string, data: object, signal: AbortSignal) =>
    post(spacePath(id) + "/" + path, data, signal),
  submit: (path: string, data: object, signal: AbortSignal) =>
    post(path, data, signal),
};
export function size(bytes: number) {
  const unit =
    bytes >= 1024 ** 3 ? 3 : bytes >= 1024 ** 2 ? 2 : bytes >= 1024 ? 1 : 0;
  return (
    Number((bytes / 1024 ** unit).toFixed(2)) +
    " " +
    ["B", "KB", "MB", "GB"][unit]
  );
}
export function date(iso: string) {
  return iso ? new Date(iso).toLocaleString("zh-CN", { hour12: false }) : "—";
}
