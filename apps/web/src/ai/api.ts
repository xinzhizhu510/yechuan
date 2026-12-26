import { ApiError, get, post, postStream } from "@/api";
import type {
  Adoption,
  AssistInput,
  Availability,
  MergedDraft,
  Preview,
  Proposal,
} from "./types";

type Progress = (text: string, bytes: number) => void;
function interrupted(id?: string) {
  return new ApiError(
    0,
    "incomplete_stream",
    "未收到完整结果，请核对用量后再试。",
    id,
  );
}
function failureStatus(code: string) {
  if (["unauthenticated", "session_changed"].includes(code)) return 401;
  if (code.endsWith("_not_found")) return 404;
  if (code.endsWith("_changed") || code === "version_conflict") return 409;
  if (
    code.endsWith("_disabled") ||
    code.endsWith("_forbidden") ||
    code === "ai_reference_audience"
  )
    return 403;
  return 502;
}
async function consume(
  response: Response,
  progress: Progress,
): Promise<Proposal> {
  const contentType = response.headers
    .get("Content-Type")
    ?.split(";")[0]
    .trim();
  if (!response.body || contentType !== "text/event-stream")
    throw interrupted();
  const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
  let buffer = "",
    text = "",
    bytes = 0,
    id = "";
  try {
    // 网络分片可能落在中文字符或事件中间，仅用完整 done 事件签发的结果进入核对步骤。
    for (;;) {
      const chunk = await reader.read();
      if (chunk.done) throw interrupted(id);
      buffer += chunk.value;
      const frames = buffer.split(/\r?\n\r?\n/);
      buffer = frames.pop()!;
      for (const frame of frames) {
        const lines = frame.split(/\r?\n/);
        const event = lines
          .find((l) => l.startsWith("event:"))
          ?.slice(6)
          .trim();
        const raw = lines
          .filter((l) => l.startsWith("data:"))
          .map((l) => l.slice(5))
          .join("\n");
        if (!raw) continue;
        const value = JSON.parse(raw);
        if (event === "start") id = value.requestId;
        else if (event === "delta" && typeof value.text === "string") {
          text += value.text;
          progress(text, bytes);
        } else if (event === "progress") {
          bytes = value.bytes;
          progress(text, bytes);
        } else if (event === "error") {
          throw new ApiError(
            failureStatus(value.code),
            value.code,
            value.message,
            value.requestId || id,
          );
        } else if (event === "done") {
          if (!value.candidate || !value.ticket || !value.expiresAt)
            throw interrupted(id);
          return value as Proposal;
        }
      }
    }
  } catch (e) {
    if (e instanceof ApiError) throw e;
    throw interrupted(id);
  } finally {
    await reader.cancel().catch(() => {});
  }
}

export function assistantApi(bookId: string, nodeId: string) {
  const base = "/books/" + bookId + "/nodes/" + nodeId + "/assist";
  return {
    status: (signal: AbortSignal) => get<Availability>(base, signal),
    preview: (input: AssistInput, signal: AbortSignal) =>
      post<Preview>(base + "/preview", input, signal),
    generate: (
      input: AssistInput,
      previewToken: string,
      signal: AbortSignal,
      progress: Progress,
    ) =>
      postStream(
        base + "/generate",
        { input, previewToken, confirmed: true },
        signal,
        (r) => consume(r, progress),
      ),
    plan: (input: Adoption, signal: AbortSignal) =>
      post<MergedDraft>(base + "/plan", input, signal),
    apply: (input: Adoption, signal: AbortSignal) =>
      post<MergedDraft>(base + "/apply", { ...input, confirmed: true }, signal),
  };
}
