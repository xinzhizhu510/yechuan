import { inject, type ComputedRef, type InjectionKey } from "vue";
import type { Directory, Space } from "./api";
import type { User } from "@/api";

export interface SpaceContext {
  current: ComputedRef<Space>;
  directory: ComputedRef<Directory>;
  ordered: ComputedRef<Space[]>;
  user: ComputedRef<User>;
  switchTo: (id: string, target?: string) => Promise<void>;
  refresh: () => Promise<boolean>;
  logout: (keepInvitation?: string) => Promise<void>;
  updated: (user: User) => void;
}
export const spaces: InjectionKey<SpaceContext> = Symbol("spaces");
export function useSpaces() {
  return inject(spaces)!;
}
export function go(path = "") {
  location.hash = path;
}
export function recent(id: string): string[] {
  try {
    const ids: unknown = JSON.parse(
      localStorage.getItem("yechuan:spaces:" + id) ?? "[]",
    );
    if (Array.isArray(ids))
      return ids.filter((value) => typeof value === "string");
  } catch {
    /* 浏览器可能关闭了存储。 */
  }
  return [];
}
export function rememberSpace(id: string, space: string) {
  const next = [space, ...recent(id).filter((item) => item !== space)].slice(
    0,
    100,
  );
  try {
    localStorage.setItem("yechuan:spaces:" + id, JSON.stringify(next));
  } catch {
    /* 深链仍能独立恢复。 */
  }
  return next;
}
export function requestedSpace() {
  return new URL(location.href).searchParams.get("space") ?? "";
}
export function spaceURL(id: string, hash: string) {
  const url = new URL(location.href);
  if (id) url.searchParams.set("space", id);
  else url.searchParams.delete("space");
  url.hash = hash;
  return url;
}
