import type { Directory, Space } from "./api.ts";

export function preferred(
  directory: Directory,
  requested: string,
  last: string,
) {
  const active = directory.items.filter((item) => item.status === "active");
  const personal = active.find((item) => item.personal);
  if (!personal) throw new Error("无法打开个人空间，请重新登录。");
  if (requested)
    return active.find((item) => item.id === requested) ?? personal;
  return (
    active.find((item) => item.isDefault) ??
    active.find((item) => item.id === last) ??
    personal
  );
}
export function sortedSpaces(items: Space[], recent: string[]) {
  const priority = (id: string) =>
    recent.indexOf(id) < 0 ? recent.length : recent.indexOf(id);
  return [...items].sort(
    (a, b) =>
      Number(b.personal) - Number(a.personal) ||
      Number(b.pinned) - Number(a.pinned) ||
      priority(a.id) - priority(b.id) ||
      a.name.localeCompare(b.name, "zh") ||
      a.id.localeCompare(b.id),
  );
}
export function parseInvite(input: string) {
  const value = input.trim().replace(/^(?:https?:\/\/[^#\s]*)?#invite\//, "");
  return /^[a-f0-9]{32}$/.test(value) ? value : "";
}
export function inviteLink(origin: string, pathname: string, code: string) {
  return origin + pathname + "#invite/" + code;
}
export function label(space: Pick<Space, "personal" | "name" | "code">) {
  return space.personal ? "个人空间" : space.name + " · " + space.code;
}
export function scopeFor(account: string, space: string) {
  return account + ":" + space;
}
