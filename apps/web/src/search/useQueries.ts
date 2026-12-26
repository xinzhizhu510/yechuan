import { computed } from "vue";
import { useLocalStorage, useSessionStorage } from "@vueuse/core";
import { toast } from "@/lib/feedback";
import type { Book } from "@/api";
import { rememberQuery, sameQuery, type Condition } from "./model";

export function historyKey(id: string) {
  return "yechuan:search:recent:" + id;
}
export function useQueries(id: string, books: () => Book[]) {
  const saved = useLocalStorage<Condition[]>("yechuan:search:saved:" + id, []);
  const history = useSessionStorage<Condition[]>(historyKey(id), []);
  // 只保留用户主动提交的查询条件，不持久化命中、正文或数量。使用前再次检查文集范围。
  function allowed(list: Condition[]) {
    const visible = new Set(
      books()
        .filter((b) => !b.deleted)
        .map((b) => b.id),
    );
    return Array.isArray(list)
      ? list.filter(
          (item) =>
            item &&
            typeof item.text === "string" &&
            Array.from(item.text).length <= 256 &&
            (item.bookId === "" || visible.has(item.bookId)),
        )
      : [];
  }
  function record(value: Condition) {
    history.value = rememberQuery(allowed(history.value), value);
  }
  function toggle(value: Condition) {
    const list = allowed(saved.value);
    if (list.some((item) => sameQuery(item, value))) {
      saved.value = list.filter((item) => !sameQuery(item, value));
      toast.success("已取消保存");
    } else {
      if (list.length >= 30) {
        toast.error("最多保存 30 条搜索，请先移除一条。");
        return;
      }
      saved.value = rememberQuery(list, value, 30);
      toast.success("搜索条件已保存在本机");
    }
  }
  return {
    saved: computed(() => allowed(saved.value)),
    recent: computed(() => allowed(history.value)),
    toggle,
    record,
    clear: () => {
      history.value = [];
      toast.success("最近搜索已清空");
    },
  };
}
