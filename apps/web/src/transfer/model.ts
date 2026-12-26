import type { Book } from "../api";

export type Scope = "published" | "latest";
export type MigrationItem = {
  path: string;
  title: string;
  kind: "doc" | "folder";
  parent: number;
  id: string;
};
export const formats = {
  mrdoc: "MrDoc",
  markdown: "Markdown",
  yechuan: "页川",
};
export type Report = {
  bookId: string;
  name: string;
  description: string;
  filename: string;
  sha256: string;
  format: keyof typeof formats;
  documents: number;
  folders: number;
  assets: number;
  items: MigrationItem[];
  issues: { code: string; path: string; message: string }[];
  createdAt: string;
};
export type Preview = { token: string; report: Report };

export function fileProblem(file: Pick<File, "name" | "size">) {
  if (!/\.(zip|md|markdown)$/i.test(file.name))
    return "请选择 ZIP 压缩包或 Markdown 文件。";
  if (new TextEncoder().encode(file.name).length > 255)
    return "文件名超过 255 字节，请缩短文件名后再导入。";
  if (/[\/\\:\p{Cc}\p{Bidi_Control}]/u.test(file.name))
    return "文件名含无效字符，请重命名后再导入。";
  if (!file.size) return "文件为空，请重新选择。";
  if (file.size > 32 * 1024 * 1024) return "文件超过 32 MiB，请拆分后再导入。";
  return "";
}

export function formatSize(bytes: number) {
  if (bytes < 1024) return bytes + " B";
  const isSmall = bytes < 1024 * 1024;
  return (
    (bytes / (isSmall ? 1024 : 1024 * 1024)).toLocaleString("zh-CN", {
      maximumFractionDigits: 2,
    }) + (isSmall ? " KiB" : " MiB")
  );
}

export function validName(name: string) {
  const value = name.trim();
  return (
    !!value &&
    Array.from(value).length <= 120 &&
    !/[\p{Cc}\p{Bidi_Control}]/u.test(value)
  );
}

export function canExport(book: Pick<Book, "role" | "deleted">, scope: Scope) {
  return !book.deleted && (scope === "published" || book.role !== "reader");
}

export function importData(
  file: File,
  confirmation?: { token: string; name: string },
) {
  const body = new FormData();
  body.append("file", file);
  if (confirmation) {
    body.append("token", confirmation.token);
    body.append("name", confirmation.name.trim());
  }
  return body;
}

// 后端以数组下标指向上级。按原顺序构建树，保留可阅读文档之下的子文档。
export interface Branch extends MigrationItem {
  index: number;
  children: Branch[];
}
export function outline(items: MigrationItem[]) {
  const roots: Branch[] = [];
  const branches: Branch[] = [];
  for (const item of items) {
    const branch = { ...item, index: branches.length, children: [] };
    (branches[item.parent]?.children ?? roots).push(branch);
    branches.push(branch);
  }
  return roots;
}
