import type { Book } from "../api";
import { parseSearch, type Condition } from "./model.ts";

export const replaceScopes = {
  body: "仅正文",
  title: "仅标题",
  all: "标题和正文",
};
export interface Replacement {
  find: string;
  replace: string;
  scope: keyof typeof replaceScopes;
}
export interface ReplacePreview extends Replacement {
  bookIds: string[];
  page: number;
  pageSize: number;
}
export interface Change {
  field: "body" | "title";
  line: number;
  before: string;
  after: string;
}
export interface Candidate {
  bookId: string;
  bookName: string;
  nodeId: string;
  title: string;
  version: number;
  count: number;
  changes: Change[];
  token?: string;
  blocked?: string;
}
export interface ReplacePage {
  items: Candidate[];
  page: number;
  pageSize: number;
  total: number;
}
export interface ReplaceRequest extends Replacement {
  bookId: string;
  nodeId: string;
  version: number;
  token: string;
  confirmed: true;
}
export type ReplaceResult = { version: number; count: number };
export const writable = (b: Book) =>
  !b.deleted && !b.archived && b.role !== "reader";
export function initialReplacement(condition: Condition): Replacement {
  const { q, terms, values } = parseSearch(condition.text);
  const word = terms[0] ?? "";
  return {
    // 不把多词、排除条件或完整语法当成要替换的原文。
    find:
      terms.length === 1 && (q === word || q === '"' + word + '"') ? word : "",
    replace: "",
    scope: values.scope === "title" ? "title" : "body",
  };
}
export const candidateKey = (item: Candidate) =>
  item.bookId + "/" + item.nodeId;
export function confirmedRequests(
  items: Candidate[],
  confirmed: ReadonlySet<string>,
  submitted: ReadonlySet<string>,
  rule: Replacement,
) {
  const requests: ReplaceRequest[] = [];
  for (const item of items) {
    const key = candidateKey(item);
    if (
      !confirmed.has(key) ||
      submitted.has(key) ||
      item.blocked ||
      !item.token ||
      !item.changes?.length
    )
      continue;
    const { bookId, nodeId, version, token } = item;
    const { find, replace, scope } = rule;
    requests.push({
      bookId,
      nodeId,
      version,
      token,
      find,
      replace,
      scope,
      confirmed: true,
    });
  }
  return requests;
}
// 只标记这次实际替换的位置。新文本中原先就存在的相同字样不应标记。
export function changeParts(change: Change, rule: Replacement, after: boolean) {
  const value = after ? change.after : change.before;
  if (
    !rule.find ||
    change.before.replaceAll(rule.find, () => rule.replace) !== change.after
  )
    return [value];
  const fragments = change.before.split(rule.find);
  if (fragments.length > 300) return [value];
  return fragments.flatMap((text, index) =>
    index === 0 ? [text] : [after ? rule.replace : rule.find, text],
  );
}
