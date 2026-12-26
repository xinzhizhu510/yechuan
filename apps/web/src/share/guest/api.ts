import { post, postDownload } from "@/api";
import type { SharedTree, SharedDocument } from "./model";

export const guestApi = {
  open: (token: string, password: string, signal: AbortSignal) =>
    post<SharedTree>("/shared/open", { token, password }, signal),
  status: (accessToken: string, signal: AbortSignal) =>
    post<SharedTree>("/shared/status", { accessToken }, signal),
  read: (
    accessToken: string,
    nodeId: string,
    version: number,
    signal: AbortSignal,
  ) =>
    post<SharedDocument>(
      "/shared/read",
      { accessToken, nodeId, version },
      signal,
    ),
  file: (
    accessToken: string,
    doc: SharedDocument,
    assetId: string,
    signal: AbortSignal,
  ) =>
    postDownload(
      assetId ? "/shared/asset" : "/shared/export",
      {
        accessToken,
        nodeId: doc.id,
        version: doc.version,
        ...(assetId ? { assetId } : {}),
      },
      signal,
    ),
};
