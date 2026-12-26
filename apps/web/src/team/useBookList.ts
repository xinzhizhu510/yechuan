import { computed, onScopeDispose, ref, shallowRef } from "vue";
import { message, transientFailure, type Book } from "@/api";
import { reconcileSessions } from "@/spaces/memory";
import { clearDrafts } from "@/editor/drafts";
import { toast } from "@/lib/feedback";
import { bookApi } from "./api";

export interface BookListPosition {
  view: string;
  group: string;
  search: string;
  scroll: number;
}

export function useBookList() {
  const books = shallowRef<Book[]>([]);
  const position = shallowRef<BookListPosition>();
  // 空列表也是一次有效响应，不能根据条数判断是首载还是刷新。
  const ready = ref(false);
  const error = ref("");
  const pending = ref(false);
  const stale = computed(() => ready.value && !!error.value);
  let request: AbortController | undefined;

  function cancel() {
    request?.abort();
    pending.value = false;
  }
  onScopeDispose(cancel);

  function reset() {
    cancel();
    position.value = undefined;
    books.value = [];
    ready.value = false;
    error.value = "";
  }

  function failed(reason: unknown) {
    // 权限失效不能继续显示旧文集、搜索预览和操作入口。
    if (!transientFailure(reason)) reset();
    if (ready.value && !error.value)
      toast.error("文集列表刷新失败，已保留上次结果。请重新加载后再操作。");
    error.value = message(reason);
  }

  async function load(userId: string) {
    cancel();
    request = new AbortController();
    const { signal } = request;
    pending.value = true;
    try {
      const next = await bookApi.list(signal);
      if (signal.aborted) return;
      const editable = new Set(
        next
          .filter((b) => b.role !== "reader" && !b.deleted && !b.archived)
          .map((b) => b.id),
      );
      for (const b of books.value) {
        if (b.role !== "reader" && !b.archived && !editable.has(b.id))
          clearDrafts(userId, b.id);
      }
      reconcileSessions(userId, next);
      books.value = next;
      ready.value = true;
      error.value = "";
      return true;
    } catch (reason) {
      if (signal.aborted) return;
      failed(reason);
      return false;
    } finally {
      if (!signal.aborted) pending.value = false;
    }
  }

  return {
    books,
    position,
    ready,
    error,
    pending,
    stale,
    cancel,
    reset,
    load,
    failed,
  };
}
