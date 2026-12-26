export interface Entry {
  id: string;
  parentId: string;
  kind: "doc" | "folder";
  title: string;
  position: number;
  version: number;
  published: number;
  withdrawn: boolean;
  pending: number;
  deleted: boolean;
  trashRoot: string;
  starred: boolean;
}
export interface Document extends Entry {
  body: string;
}
export interface Revision {
  version: number;
  title: string;
  author: string;
  createdAt: string;
}
export type Command =
  | "doc"
  | "folder"
  | "rename"
  | "move"
  | "copy"
  | "up"
  | "down"
  | "star"
  | "delete"
  | "restore"
  | "publish"
  | "submit"
  | "approve"
  | "reject"
  | "withdraw"
  | "revert";
export type Filter = "all" | "starred" | "drafts" | "pending" | "trash";
export function status(n: Entry) {
  if (n.kind === "folder") return "目录";
  if (n.pending)
    return n.pending === n.version ? "待审核" : "待审核 · 有新修改";
  if (!n.published) return n.withdrawn ? "已撤下" : "草稿";
  return n.published === n.version ? "已发布" : "有未发布修改";
}
export function ancestors(n: Entry, nodes: Entry[]) {
  return parentPath(n, new Map(nodes.map((item) => [item.id, item])));
}
function parentPath(n: Entry, byId: ReadonlyMap<string, Entry>) {
  const path: Entry[] = [];
  const seen = new Set([n.id]);
  let parent = byId.get(n.parentId);
  while (parent && !seen.has(parent.id)) {
    path.unshift(parent);
    seen.add(parent.id);
    parent = byId.get(parent.parentId);
  }
  return path;
}
export function tree(nodes: Entry[], filter: Filter, query: string) {
  const groups = new Map<string, Entry[]>();
  const term = query.trim().toLowerCase();
  for (const n of nodes) {
    if (filter === "trash" ? !n.deleted || n.trashRoot !== n.id : n.deleted)
      continue;
    if (filter === "starred" && !n.starred) continue;
    if (
      filter === "drafts" &&
      (n.kind === "folder" || n.published === n.version)
    )
      continue;
    if (filter === "pending" && !n.pending) continue;
    if (term && !n.title.toLowerCase().includes(term)) continue;
    const parent = filter === "all" && !term ? n.parentId : "";
    const group = groups.get(parent) ?? [];
    group.push(n);
    groups.set(parent, group);
  }
  for (const items of groups.values())
    items.sort((a, b) => a.position - b.position || a.id.localeCompare(b.id));
  return groups;
}
// 同一批选项共用目录索引，避免每个选项都重新遍历整棵树。
export function entryOptions(nodes: Entry[], choices: Entry[]) {
  const byId = new Map(nodes.map((item) => [item.id, item]));
  return choices.map((item) => ({
    label: [...parentPath(item, byId), item]
      .map((part) => part.title)
      .join(" / "),
    value: item.id,
  }));
}
export function destinations(nodes: Entry[], item: Entry) {
  const byId = new Map(nodes.map((node) => [node.id, node]));
  return nodes.filter(
    (n) =>
      !n.deleted &&
      n.id !== item.id &&
      !parentPath(n, byId).some((p) => p.id === item.id),
  );
}
