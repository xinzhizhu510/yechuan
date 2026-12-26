export type SharedItem = {
  id: string;
  parentId: string;
  kind: "doc" | "folder";
  title: string;
  version: number;
};
export type SharedTree = {
  accessToken: string;
  expiresAt: string;
  bookName: string;
  single: boolean;
  fixed: boolean;
  allowCopy: boolean;
  allowDownload: boolean;
  allowExport: boolean;
  items: SharedItem[];
};
export type SharedDocument = {
  id: string;
  version: number;
  title: string;
  body: string;
};

export function outline(items: SharedItem[]) {
  const children = new Map<string, SharedItem[]>();
  for (const item of items) {
    const list = children.get(item.parentId) ?? [];
    list.push(item);
    children.set(item.parentId, list);
  }
  // 按服务端给出的同级顺序展平，不依赖父节点先于子节点到达。
  const result: { item: SharedItem; depth: number }[] = [];
  const queue = (children.get("") ?? [])
    .map((item) => ({ item, depth: 0 }))
    .reverse();
  const seen = new Set<string>();
  while (queue.length) {
    const entry = queue.pop()!;
    if (seen.has(entry.item.id)) continue;
    seen.add(entry.item.id);
    result.push(entry);
    const nested = children.get(entry.item.id) ?? [];
    for (let i = nested.length - 1; i >= 0; i--)
      queue.push({ item: nested[i], depth: entry.depth + 1 });
  }
  return result;
}
export function fileName(disposition: string, fallback: string) {
  const utf = /filename\*=utf-8''([^;]+)/i.exec(disposition);
  let name = /filename="([^"]+)"|filename=([^;]+)/i.exec(disposition);
  let value = name?.[1] ?? name?.[2] ?? fallback;
  if (utf)
    try {
      value = decodeURIComponent(utf[1]);
    } catch {
      value = fallback;
    }
  return value.replace(/[\\/:*?"<>|\u0000-\u001f]/g, "_") || "附件";
}
