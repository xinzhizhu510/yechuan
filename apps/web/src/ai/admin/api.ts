import { get, post } from "@/api";
import type { Page } from "@/composables/useServerPagination";

export interface AiPermission {
  enabled: boolean;
  version: number;
}
interface Limits extends AiPermission {
  dailyLimit: number;
  monthlyLimit: number;
}
export interface PlatformPolicy extends Limits {
  concurrency: number;
}
export interface ModelSettings extends Limits {
  spaceId: string;
  endpoint: string;
  model: string;
  keyConfigured: boolean;
  platformEnabled: boolean;
}
type ModelInput = Limits &
  Pick<ModelSettings, "endpoint" | "model"> & { apiKey?: string };
export interface ProbeResult {
  success: boolean;
  host: string;
  model: string;
  durationMs: number;
}
export type UsageScope = "mine" | "space" | "platform";
export interface UsageItem {
  id: string;
  requestId: string;
  userId: string;
  spaceId: string;
  action: string;
  model: string;
  status: string;
  startedAt: string;
  durationMs: number | null;
  inputTokens: number | null;
  outputTokens: number | null;
}
export interface UsageTotals {
  today: number;
  month: number;
  unknown: number;
  inputTokens: number;
  outputTokens: number;
}
export type PermissionTarget = {
  kind: "member" | "book";
  id: string;
  name: string;
};
function permissionPath(target: PermissionTarget) {
  const id = encodeURIComponent(target.id);
  return target.kind === "book"
    ? "/books/" + id + "/ai-policy"
    : "/ai/members/" + id;
}

const policyPath = "/admin/ai/policy";
const settingsPath = "/ai/settings";
export const aiAdmin = {
  getPolicy: (signal: AbortSignal) => get<PlatformPolicy>(policyPath, signal),
  savePolicy: (input: PlatformPolicy, signal: AbortSignal) =>
    post<PlatformPolicy>(policyPath, input, signal),
  getSettings: (signal: AbortSignal) =>
    get<ModelSettings>(settingsPath, signal),
  saveSettings: (input: ModelInput, signal: AbortSignal) =>
    post<ModelSettings>(settingsPath, input, signal),
  clearSettings: (version: number, signal: AbortSignal) =>
    post<ModelSettings>(
      settingsPath,
      { version, enabled: false, clearKey: true },
      signal,
    ),
  // 连接测试只允许使用已落库的版本，不携带输入中的凭据和正文。
  probe: (version: number, signal: AbortSignal) =>
    post<ProbeResult>(settingsPath + "/test", { version }, signal),
  getPermission: (target: PermissionTarget, signal: AbortSignal) =>
    get<AiPermission>(permissionPath(target), signal),
  savePermission: (
    target: PermissionTarget,
    input: AiPermission,
    signal: AbortSignal,
  ) => post<AiPermission>(permissionPath(target), input, signal),
  usagePath: "/ai/usage",
  usage: (path: string, scope: UsageScope, signal: AbortSignal) =>
    get<Page<UsageItem> & UsageTotals>(path + "&scope=" + scope, signal),
};
