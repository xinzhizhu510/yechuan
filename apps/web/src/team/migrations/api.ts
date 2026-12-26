import { get, post, ApiError, message } from "@/api";
import type { Page } from "@/composables/useServerPagination";
import type { StorageDriver } from "../storage";
import {
  opposite,
  type Confirmation,
  type Failure,
  type Job,
  type Preview,
} from "./model";

const base = "/admin/storage/migrations";
const path = (id: string) => base + "/" + id;
export const migrationApi = {
  historyPath: base,
  failuresPath: (id: string) => path(id) + "/failures",
  history: (url: string, signal: AbortSignal) => get<Page<Job>>(url, signal),
  failures: (url: string, signal: AbortSignal) =>
    get<Page<Failure>>(url, signal),
  detail: (id: string, signal: AbortSignal) => get<Job>(path(id), signal),
  preview(source: StorageDriver, signal: AbortSignal) {
    const params = new URLSearchParams({ source, target: opposite(source) });
    return get<Preview>(base + "/preview?" + params, signal);
  },
  // 重试仅提交重新预览的配置版本，范围由服务器按原任务的失败记录确定。
  submit(input: Confirmation, signal: AbortSignal) {
    if (input.action === "cancel")
      return post<Job>(path(input.job.id) + "/cancel", {}, signal);
    const { source, target, version } = input.preview;
    return input.action === "retry"
      ? post<Job>(path(input.job.id) + "/retry", { version }, signal)
      : post<Job>(base, { source, target, version }, signal);
  },
};

export function migrationError(reason: unknown) {
  const text = message(reason);
  return reason instanceof ApiError && reason.requestId && reason.status >= 500
    ? text + "（请求编号 " + reason.requestId + "）"
    : text;
}
