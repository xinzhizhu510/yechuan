import { get, post } from "@/api";
import type {
  Connection,
  Template,
  Overview,
  Policy,
  Level,
  Grant,
  EventRow,
  Proposal,
} from "./types";
type Change = {
  action:
    | "create"
    | "update"
    | "rotate"
    | "pause"
    | "resume"
    | "revoke"
    | "saveTemplate"
    | "deleteTemplate";
  connection?: Connection;
  template?: Template;
  days?: number;
};
const base = "/connectors";
export const connectors = {
  load: (signal?: AbortSignal) => get<Overview>(base, signal),
  save: (data: Change, signal?: AbortSignal) =>
    post<{ token?: string; connection?: Connection }>(base, data, signal),
  events: (
    level: Level | "mine",
    params: {
      page: number;
      pageSize: number;
      pending?: boolean;
      connectionId?: string;
      state?: string;
      tool?: string;
      userId?: string;
      from?: string;
      to?: string;
      spaceId?: string;
    },
    signal?: AbortSignal,
  ) => {
    const query = new URLSearchParams();
    for (const [key, value] of Object.entries(params))
      if (value !== undefined && value !== "") query.set(key, String(value));
    return get<{
      items: EventRow[];
      total: number;
      page: number;
      pageSize: number;
    }>(base + "/" + level + "/events?" + query, signal);
  },
  policy: (level: Level, signal?: AbortSignal) =>
    get<{ policy: Policy; grants: Grant[]; total: number }>(
      base + "/" + level + "/policy",
      signal,
    ),
  changePolicy: (
    level: Level,
    data: {
      action: "save" | "revoke";
      policy?: Policy;
      id?: string;
      version?: number;
    },
    signal?: AbortSignal,
  ) => post(base + "/" + level + "/policy", data, signal),
  review: (id: string, signal?: AbortSignal) =>
    get<Proposal | { outcome: string; version: number }>(
      base + "/review/" + id,
      signal,
    ),
  decide: (id: string, decision: "accept" | "reject", signal?: AbortSignal) =>
    post<{ state: string; version: number }>(
      base + "/review/" + id,
      { decision },
      signal,
    ),
};
