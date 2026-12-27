import type { Connection, Location, Overview, Target } from "./types.ts";

export const readOnly = ["search", "read"];
export const recording = [...readOnly, "create", "append", "upload", "update"];
export function target({
  spaceId = "",
  bookId = "",
  parentId = "",
}: Partial<Target> = {}): Target {
  return { spaceId, bookId, parentId };
}
export function key(t: Target) {
  return [t.spaceId, t.bookId, t.parentId].join("/");
}
export function locationName(t?: Location) {
  return t
    ? [t.spaceName, t.bookName, t.path].filter(Boolean).join(" / ")
    : "位置不可用";
}
export function locate(data: Overview, t: Target) {
  return data.locations.find((l) => key(l) === key(t));
}
// 名称可能重复。授权继承与试算都按 ID 链匹配，绝不按目录名前缀推断。
export function covers(scope: Target, l: Location) {
  return (
    scope.spaceId === l.spaceId &&
    scope.bookId === l.bookId &&
    (!scope.parentId ||
      scope.parentId === l.parentId ||
      l.ancestors?.includes(scope.parentId) === true)
  );
}
export function choices(data: Overview, c: Connection) {
  if (!c.permissions.includes("create")) return [];
  return data.locations.filter(
    (l) =>
      !l.archived &&
      l.permissions.includes("create") &&
      c.scopes.some((s) => covers(s, l)),
  );
}
export function route(
  data: Overview,
  c: Connection,
  project: string,
  { title = "", explicit }: { title?: string; explicit?: Target } = {},
) {
  const projectId = project.trim().toLowerCase();
  const rule = c.rules.find(
    (r) => projectId !== "" && r.project.trim().toLowerCase() === projectId,
  );
  // 与保存时的选择顺序一致。先选目标再验权，不能因查不到指定目录而转存到其他空间。
  const destination = explicit ?? rule?.target ?? c.destination;
  const current = choices(data, c).find((l) => key(l) === key(destination));
  const needsClassification = Boolean(
    current && !explicit && !rule && c.smart && title.trim(),
  );
  const source = explicit ? "指定位置" : rule ? "项目映射" : "默认位置";
  return {
    location: current,
    needsClassification,
    source: !current
      ? source + "已失效"
      : needsClassification
        ? "智能分类待判断"
        : rule && !explicit
          ? "命中项目映射"
          : "使用" + source,
    template: data.templates.find(
      (t) => t.id === (rule?.templateId || c.templateId),
    ),
  };
}
export function invalidRules(data: Overview, c: Connection) {
  if (!c.permissions.includes("create")) return "";
  const writable = choices(data, c);
  const valid = (t: Target) => writable.some((l) => key(l) === key(t));
  if (!valid(c.destination)) return "请选择可写的默认位置。";
  const projects = new Set<string>();
  for (const r of c.rules) {
    const p = r.project.trim().toLowerCase();
    if (!p || projects.has(p)) return "请填写不重复的项目标识。";
    projects.add(p);
    if (!valid(r.target))
      return (
        "项目「" + r.project + "」的保存位置已不可用，请重新选择或移除映射。"
      );
  }
  return "";
}
export function limited(data: Overview, c: Connection) {
  return (
    !c.scopes.length ||
    c.scopes.some((s) => {
      const l = locate(data, s);
      return !l || c.permissions.every((p) => !l.permissions.includes(p));
    }) ||
    Boolean(invalidRules(data, c))
  );
}
export function badge(data: Overview, c: Connection) {
  switch (c.status) {
    case "paused":
      return { tone: "neutral", text: "已停用" } as const;
    case "expired":
      return { tone: "danger", text: "已过期" } as const;
    case "revoked":
      return { tone: "neutral", text: "已撤销" } as const;
  }
  if (!data.policy.enabled || limited(data, c))
    return { tone: "warning", text: "部分受限" } as const;
  if (c.status === "active") return { tone: "success", text: "可用" } as const;
  return { tone: "info", text: "待验证" } as const;
}
export function dateText(value: string) {
  return value && new Date(value).getFullYear() > 1
    ? new Date(value).toLocaleString("zh-CN", {
        dateStyle: "medium",
        timeStyle: "short",
      })
    : "尚无记录";
}
export function expiring(c: Connection) {
  const days = Math.ceil((Date.parse(c.expiresAt) - Date.now()) / 86400000);
  return days > 0 && days <= 7 ? days + " 天内到期" : "";
}
