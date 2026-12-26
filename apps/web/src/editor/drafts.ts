export type Pending = { title: string; body: string; version: number };
const prefix = "yechuan:pending:";
export function draftKey(user: string, book: string, id: string) {
  return prefix + [user, book, id].join(":");
}
// 仅在当前浏览器标签内暂存，重新读取成功并确认仍可编辑后才允许比较和恢复。
export function lookup(key: string) {
  try {
    const value = JSON.parse(sessionStorage.getItem(key) ?? "null");
    if (
      Number.isSafeInteger(value?.version) &&
      typeof value?.title === "string" &&
      typeof value.body === "string"
    )
      return value as Pending;
  } catch {
    /* 隐私模式或存储不可用，保留内存中的正文。 */
  }
}
export function keep(key: string, value?: Pending) {
  try {
    if (value) sessionStorage.setItem(key, JSON.stringify(value));
    else sessionStorage.removeItem(key);
    return true;
  } catch {
    return false;
  }
}
export function clearDrafts(user: string, book?: string) {
  const scope = prefix + user + ":" + (book ? book + ":" : "");
  try {
    for (const key of Object.keys(sessionStorage))
      if (key.startsWith(scope)) sessionStorage.removeItem(key);
  } catch {
    /* 用户禁用存储。 */
  }
}
