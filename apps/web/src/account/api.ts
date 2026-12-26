import { get, post, type Session, type User } from "@/api";
import type { AvatarId } from "./avatars";

type Credentials = { name: string; password: string };
export type Registration = Session["registration"];
export interface Device {
  id: string;
  device: string;
  current: boolean;
  startedAt: string;
  expiresAt: string;
}
export interface Policy {
  registration: Registration;
  allowTeams: boolean;
  defaultCanCreate: boolean;
  allowExternal: boolean;
  version: number;
  externalShares: number;
}
export interface RegistrationResult {
  user: User;
  recoveryCode: string;
}
export const accountActions = {
  disable: "停用账号",
  enable: "恢复账号",
  reset: "重置密码",
  promote: "设为平台管理员",
  demote: "撤销管理员权限",
} as const;
export type AccountAction = keyof typeof accountActions;
const policyPath = "/admin/account-policy";
export const identityApi = {
  register: (
    input: Credentials & { nickname: string; inviteCode: string },
    signal: AbortSignal,
  ) => post<RegistrationResult>("/register", input, signal),
  recover: (
    input: Credentials & { recoveryCode: string },
    signal: AbortSignal,
  ) => post("/recover", input, signal),
  profile: (nickname: string, avatar: AvatarId, signal: AbortSignal) =>
    post<User>("/account/profile", { nickname, avatar }, signal),
  password: (currentPassword: string, password: string, signal: AbortSignal) =>
    post<User>("/account/password", { currentPassword, password }, signal),
  recovery: (currentPassword: string, signal: AbortSignal) =>
    post<{ recoveryCode: string }>(
      "/account/recovery",
      { currentPassword },
      signal,
    ),
  devices: (signal: AbortSignal) => get<Device[]>("/account/devices", signal),
  logoutOthers: (id: string, signal: AbortSignal) =>
    post("/account/devices", id ? { id } : { others: true }, signal),
  readPolicy: (signal: AbortSignal) => get<Policy>(policyPath, signal),
  savePolicy: (
    {
      registration,
      allowTeams,
      defaultCanCreate,
      allowExternal,
      version,
    }: Policy,
    signal: AbortSignal,
  ) =>
    post<Policy>(
      policyPath,
      { registration, allowTeams, defaultCanCreate, allowExternal, version },
      signal,
    ),
  manage: (
    id: string,
    action: AccountAction,
    currentPassword: string,
    password: string,
    signal: AbortSignal,
  ) =>
    post(
      "/users/" + id + "/manage",
      { action, currentPassword, password },
      signal,
    ),
};
export function passwordProblem(password: string) {
  const bytes = new TextEncoder().encode(password).length;
  return !password.trim()
    ? "请输入密码"
    : bytes < 10 || bytes > 72
      ? "密码需为 10 至 72 字节，当前为 " + bytes + " 字节。"
      : "";
}
export function nicknameProblem(value: string) {
  const nickname = value.trim();
  return Array.from(nickname).length > 32 || /\p{Cc}/u.test(nickname)
    ? "昵称最多 32 个字符，不能包含控制字符。"
    : "";
}
