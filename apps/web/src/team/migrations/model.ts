import type { useServerPagination } from "@/composables/useServerPagination";
import { driverNames, type StorageDriver } from "../storage.ts";

export type Pagination<T> = ReturnType<typeof useServerPagination<T>>;

type Counts = {
  source: StorageDriver;
  target: StorageDriver;
  version: number;
  assets: number;
  imports: number;
  totalFiles: number;
  totalBytes: number;
};
export type Preview = Counts & { configured: boolean; activeId: string };
export type Job = Counts & {
  id: string;
  createdBy: string;
  retryOf: string;
  status:
    | "queued"
    | "running"
    | "cancelling"
    | "completed"
    | "partial"
    | "failed"
    | "cancelled";
  succeeded: number;
  failed: number;
  remaining: number;
  movedBytes: number;
  createdAt: string;
  updatedAt: string;
  finishedAt: string | null;
};
export type Failure = {
  kind: "assets" | "imports";
  recordId: string;
  sizeBytes: number;
  code: string;
  message: string;
};
export type Confirmation =
  | { action: "start"; preview: Preview }
  | { action: "retry"; preview: Preview; job: Job }
  | { action: "cancel"; job: Job };

export const statusLabel: Record<Job["status"], string> = {
  queued: "排队中",
  running: "迁移中",
  cancelling: "正在取消",
  completed: "全部成功",
  partial: "部分失败",
  failed: "全部失败",
  cancelled: "已取消",
};
export const statusTone = {
  queued: "info",
  running: "info",
  cancelling: "warning",
  completed: "success",
  partial: "warning",
  failed: "danger",
  cancelled: "neutral",
} as const satisfies Record<Job["status"], string>;

export function direction(job: Pick<Job, "source" | "target">) {
  return driverNames[job.source] + " → " + driverNames[job.target];
}
export function opposite(source: StorageDriver): StorageDriver {
  return source === "mysql" ? "cos" : "mysql";
}
export function active(job: Job) {
  return (
    job.status === "queued" ||
    job.status === "running" ||
    job.status === "cancelling"
  );
}
export function canCancel(job: Job) {
  return job.status === "queued" || job.status === "running";
}
export function canStart(plan: Preview) {
  // 环境配置的版本为 0，同样是合法的预览。
  return plan.configured && !plan.activeId && plan.totalFiles > 0;
}
export function percent(job: Job) {
  // 完成比例只反映处理量，部分失败也可能达到 100%。
  return job.totalFiles
    ? Math.floor((100 * (job.succeeded + job.failed)) / job.totalFiles)
    : 0;
}
export function bytes(n: number) {
  const units = ["B", "KiB", "MiB", "GiB", "TiB", "PiB"];
  const index =
    n < 1024
      ? 0
      : Math.min(units.length - 1, Math.floor(Math.log(n) / Math.log(1024)));
  return (
    (n / 1024 ** index).toLocaleString("zh-CN", { maximumFractionDigits: 2 }) +
    " " +
    units[index]
  );
}
export function timestamp(iso: string) {
  return new Date(iso).toLocaleString("zh-CN", { hour12: false });
}
