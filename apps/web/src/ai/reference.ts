import { nodeApi } from "@/library/api";
import { ApiError, type Book } from "@/api";
import type { ReferenceSource } from "./types";

export function allowedReference(
  book: Book | undefined,
  source: ReferenceSource["source"],
) {
  return (
    !!book &&
    !book.archived &&
    !book.deleted &&
    (source !== "draft" || book.role !== "reader")
  );
}

export async function readReference(ref: ReferenceSource, signal: AbortSignal) {
  const reader = nodeApi(ref.bookId, signal);
  // 先核对当前发布指针。只有编辑者读到的最新草稿可能与发布版不同，不能凭旧版号读取历史。
  const current = await reader.read(ref.nodeId);
  signal.throwIfAborted();
  const published = ref.source === "published";
  const item =
    published &&
    current.published === ref.version &&
    current.version !== ref.version
      ? await reader.read(ref.nodeId, ref.version)
      : current;
  signal.throwIfAborted();
  if (
    item.kind !== "doc" ||
    item.deleted ||
    item.version !== ref.version ||
    (published
      ? item.published !== ref.version || item.withdrawn
      : item.published === ref.version)
  ) {
    throw new ApiError(
      409,
      "ai_reference_changed",
      "文档已更新，请返回搜索结果重新选择版本。",
    );
  }
  const alternate: ReferenceSource | undefined =
    current.published &&
    current.published !== current.version &&
    !current.withdrawn
      ? {
          bookId: ref.bookId,
          nodeId: ref.nodeId,
          title: current.title,
          source: published ? "draft" : "published",
          version: published ? current.version : current.published,
        }
      : undefined;
  return { item, alternate };
}
