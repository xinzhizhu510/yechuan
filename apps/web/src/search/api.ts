import { get, post } from "@/api";
import type { Page } from "@/composables/useServerPagination";
import type { Hit, SmartFolder, Condition } from "./model";
import type {
  ReplacePage,
  ReplacePreview,
  ReplaceRequest,
  ReplaceResult,
} from "./replace";

// 地址仅用于同源 API 请求，搜索内容不会写入页面 URL。
export const searchApi = {
  results: (path: string, signal: AbortSignal) => get<Page<Hit>>(path, signal),
  folders: (signal: AbortSignal) =>
    get<SmartFolder[]>("/search/folders", signal),
  saveFolder: (
    condition: Condition & { name: string },
    folder: SmartFolder | undefined,
    signal: AbortSignal,
  ) =>
    folder
      ? post<{ id: string }>(
          "/search/folders/" + folder.id,
          { ...condition, action: "update", version: folder.version },
          signal,
        )
      : post<{ id: string }>("/search/folders", condition, signal),
  removeFolder: (folder: SmartFolder, signal: AbortSignal) =>
    post<{ id: string }>(
      "/search/folders/" + folder.id,
      { action: "delete", version: folder.version },
      signal,
    ),
  preview: (data: ReplacePreview, signal: AbortSignal) =>
    post<ReplacePage>("/search/replace/preview", data, signal),
  apply: (data: ReplaceRequest, signal: AbortSignal) =>
    post<ReplaceResult>("/search/replace/apply", data, signal),
};
