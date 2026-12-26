import {
  get,
  post,
  type Book,
  type Role,
  type Session,
  type User,
} from "@/api";
import type { Article } from "@/workspace";
import type { StorageRequest, StorageSettings } from "./storage";

type Credentials = { name: string; password: string };
type BookInfo = Pick<Book, "name" | "description" | "visibility" | "review">;
type Preferences = Pick<Book, "group" | "position" | "pinned" | "starred">;
export type BookChange =
  | ({ action: "update" } & BookInfo)
  | ({ action: "preference" } & Preferences)
  | { action: "transfer"; name: string }
  | { action: "restore" | "archive" | "unarchive" | "delete" };

export const sessionApi = {
  read: (signal?: AbortSignal) => get<Session>("/session", signal),
  setup: (
    account: Credentials,
    code: string,
    registration: Session["registration"],
    signal?: AbortSignal,
  ) => post<User>("/setup", { ...account, code, registration }, signal),
  login: (account: Credentials, signal?: AbortSignal) =>
    post<User>("/login", account, signal),
  logout: () => post("/logout"),
  demo: (signal?: AbortSignal) => get<Article[]>("/demo", signal),
};

export const accountApi = {
  path: "/users",
  create: (
    account: Credentials & { canCreate: boolean },
    signal?: AbortSignal,
  ) => post("/users", account, signal),
  grant: (id: string, canCreate: boolean, signal?: AbortSignal) =>
    post("/users/" + id, { canCreate }, signal),
};

const storagePath = "/admin/storage";
export const storageApi = {
  read: (signal: AbortSignal) => get<StorageSettings>(storagePath, signal),
  // 探测当前表单的配置，测试成功也不改变线上写入方式。
  test: (
    input: Extract<StorageRequest, { driver: "cos" }>,
    signal: AbortSignal,
  ) => post<{ ok: true }>(storagePath + "/test", input, signal),
  save: (input: StorageRequest, signal: AbortSignal) =>
    post<StorageSettings>(storagePath, input, signal),
};

const membersPath = (id: string) => "/books/" + id + "/members";
export const bookApi = {
  list: (signal?: AbortSignal) => get<Book[]>("/books", signal),
  example: () => post<{ id: string }>("/books/example"),
  create: (info: BookInfo, signal?: AbortSignal) =>
    post<{ id: string }>("/books", info, signal),
  change: (
    id: string,
    version: number,
    change: BookChange,
    signal?: AbortSignal,
  ) => post("/books/" + id, { ...change, version }, signal),
  membersPath,
  // 新增和编辑使用同一接口，新增时让服务端核实成员是否已在其他分页中。
  member: (
    id: string,
    input: {
      name: string;
      role: Exclude<Role, "owner"> | "remove";
      version: number;
      expectNew: boolean;
    },
    signal?: AbortSignal,
  ) => post(membersPath(id), input, signal),
};
