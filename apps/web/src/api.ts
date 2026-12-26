export interface User {
  id: string;
  name: string;
  nickname: string;
  avatar: string;
  disabled: boolean;
  personalShare: boolean;
  mustChangePassword: boolean;
  admin: boolean;
  canCreate: boolean;
}
export interface Session {
  setup: boolean;
  registration: "open" | "invite" | "closed";
  user: User | null;
}
export type Role = "owner" | "admin" | "editor" | "reader";
export interface Member {
  id: string;
  name: string;
  role: Role;
}
export interface Book {
  externalShares?: number;
  id: string;
  name: string;
  description: string;
  visibility: "private" | "members" | "team";
  review: boolean;
  role: Role;
  archived: boolean;
  deleted: boolean;
  version: number;
  group: string;
  pinned: boolean;
  starred: boolean;
  position: number;
}

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly requestId?: string;
  constructor(
    status: number,
    code: string,
    message: string,
    requestId?: string,
  ) {
    super(message);
    this.status = status;
    this.code = code;
    this.requestId = requestId;
  }
}
// 仅在请求范围未变化且故障可重试时允许保留已有展示数据。
export function transientFailure(error: unknown) {
  const status = (error as { status?: unknown })?.status;
  return (
    typeof status === "number" &&
    ([0, 408, 429].includes(status) || status >= 500)
  );
}
// 写请求中断时服务端可能已经提交。限流明确拒绝了请求，不应锁住表单要求核对。
export function writeResultUnknown(error: unknown) {
  return (
    transientFailure(error) && (error as { status: number }).status !== 429
  );
}
let account = "",
  space = "";
let scope = new AbortController();
export function expectUser(id: string, spaceId = "") {
  if (account !== id || space !== spaceId) {
    // 切换工作区后，旧请求始终保留原空间标识，迟到结果不再进入当前页面。
    scope.abort();
    scope = new AbortController();
  }
  account = id;
  space = spaceId;
}
export interface Download {
  blob: Blob;
  disposition: string;
}
async function request<T>(
  path: string,
  options: RequestInit,
  binary = false,
  timeoutMs = 20000,
  consume?: (response: Response) => Promise<T>,
): Promise<T> {
  const timeout = AbortSignal.timeout(timeoutMs);
  const expected = account;
  const bound = path === "/demo" ? new AbortController().signal : scope.signal;
  let response: Response;
  let payload;
  try {
    const headers = new Headers(options.headers);
    if (expected) headers.set("X-Expected-User", expected);
    if (space && !path.startsWith("/shared/")) headers.set("X-Space-Id", space);
    response = await fetch("/api" + path, {
      ...options,
      headers,
      signal: AbortSignal.any([
        timeout,
        bound,
        ...(options.signal ? [options.signal] : []),
      ]),
      cache: "no-store",
    });
    payload =
      consume && response.ok
        ? await consume(response)
        : binary && response.ok
          ? {
              blob: await response.blob(),
              disposition: response.headers.get("Content-Disposition") ?? "",
            }
          : await response.json();
  } catch (error) {
    if (options.signal?.aborted || bound.aborted) throw error;
    if (error instanceof ApiError) {
      if (error.status === 401 && expected === account)
        window.dispatchEvent(new Event("session-expired"));
      throw error;
    }
    throw new ApiError(
      0,
      "network",
      options.method === "POST"
        ? "请求中断，请刷新确认操作结果。"
        : "连接失败，请检查网络并重试。",
    );
  }
  if (!response.ok) {
    if (
      payload?.code === "space_not_found" &&
      space &&
      !bound.aborted &&
      !options.signal?.aborted &&
      path === "/books"
    ) {
      window.dispatchEvent(new Event("space-expired"));
    }
    // 旧账号的迟到响应不能结束新账号的会话。
    if (
      response.status === 401 &&
      expected === account &&
      !bound.aborted &&
      !options.signal?.aborted &&
      path !== "/login" &&
      path !== "/setup"
    )
      window.dispatchEvent(new Event("session-expired"));
    throw new ApiError(
      response.status,
      payload?.code ?? "failed",
      payload?.message ?? "请求失败，请稍后再试。",
      payload?.requestId,
    );
  }
  bound.throwIfAborted();
  options.signal?.throwIfAborted();
  return payload as T;
}
// 事件流也绑定账号、空间和超时。流开始前的失败仍由统一 JSON 错误处理接管。
export function postStream<T>(
  path: string,
  data: unknown,
  signal: AbortSignal,
  consume: (response: Response) => Promise<T>,
) {
  return request<T>(
    path,
    {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        Accept: "text/event-stream",
        "X-Operation-Id": crypto.randomUUID(),
      },
      body: JSON.stringify(data),
      signal,
    },
    false,
    120000,
    consume,
  );
}
export function get<T>(path: string, signal?: AbortSignal) {
  return request<T>(path, { signal });
}
export function post<T = void>(
  path: string,
  data: unknown = {},
  signal?: AbortSignal,
) {
  return request<T>(path, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "X-Operation-Id": crypto.randomUUID(),
    },
    body: JSON.stringify(data),
    signal,
  });
}
// 迁移包独立使用较长超时。让浏览器按实际文件内容生成 multipart 边界。
export function postForm<T>(path: string, body: FormData, signal: AbortSignal) {
  return request<T>(
    path,
    {
      method: "POST",
      headers: { "X-Operation-Id": crypto.randomUUID() },
      body,
      signal,
    },
    false,
    120000,
  );
}
export function getDownload(path: string, signal: AbortSignal) {
  return request<Download>(path, { signal }, true, 120000);
}
// 使用请求体传递限时阅读凭据，下载地址不会进入链接、缓存或访问日志。
export function postDownload(path: string, data: unknown, signal: AbortSignal) {
  return request<Download>(
    path,
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(data),
      signal,
    },
    true,
  );
}
export function message(error: unknown) {
  return error instanceof Error ? error.message : "操作失败，请稍后重试。";
}
