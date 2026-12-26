import { computed, ref, shallowRef, watch } from "vue";
import { ApiError, message, transientFailure, type Book } from "@/api";
import { useRefresh } from "@/composables/useRefresh";
import { toast } from "@/lib/feedback";
import { searchApi } from "./api";
import type { Hit } from "./model";

// 组件按账号重建。即使查询相同，角色、文集版本或可见范围变化也要立即撤下旧内容。
export function searchScope(books: Book[]) {
  return JSON.stringify(
    books.map((b) => [
      b.id,
      b.version,
      b.role,
      b.visibility,
      b.archived,
      b.deleted,
    ]),
  );
}

export function useResults(path: () => string, books: () => Book[], delay = 0) {
  const rows = shallowRef<Hit[]>([]),
    total = ref(0),
    loading = ref(false),
    error = ref(""),
    invalidQuery = ref(false),
    refreshError = ref(false),
    received = ref(0);
  const access = computed(() => searchScope(books()));
  let request: AbortController | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let loaded = false;

  function cancel() {
    clearTimeout(timer);
    request?.abort();
    loading.value = false;
  }
  function invalidate(reason = "") {
    cancel();
    loaded = false;
    rows.value = [];
    total.value = 0;
    refreshError.value = false;
    invalidQuery.value = false;
    error.value = reason;
  }
  async function retry() {
    cancel();
    const url = path();
    if (!url) return;
    error.value = "";
    invalidQuery.value = false;
    loading.value = true;
    request = new AbortController();
    const { signal } = request;
    try {
      const next = await searchApi.results(url, signal);
      if (signal.aborted) return;
      rows.value = next.items;
      total.value = next.total;
      loaded = true;
      refreshError.value = false;
      received.value++;
      return true;
    } catch (e) {
      if (signal.aborted) return;
      // 只有同一授权快照的瞬时故障可以保留数据。首次失败和失权不能误报为空列表。
      if (loaded && transientFailure(e)) {
        if (!refreshError.value)
          toast.error("刷新搜索结果失败，已保留上次结果。请重新加载后再操作。");
        refreshError.value = true;
      } else {
        invalidate(message(e));
        // 引号、排除项与长度由服务端解释。条件不合法时需要修改输入，直接重试不会恢复。
        invalidQuery.value =
          e instanceof ApiError && e.code === "invalid_search";
      }
      return false;
    } finally {
      if (!signal.aborted) loading.value = false;
    }
  }
  watch(
    [path, access],
    ([url], _, cleanup) => {
      invalidate();
      if (!url) return;
      cleanup(cancel);
      // 快捷搜索延迟发起请求，中文选词由 Input 的 v-model 处理。
      loading.value = true;
      if (delay) timer = setTimeout(retry, delay);
      else void retry();
    },
    { immediate: true },
  );
  useRefresh(async () => {
    if (!path() || loading.value || error.value) return;
    return retry();
  }, 30000);
  return {
    rows,
    total,
    error,
    invalidQuery,
    refreshError,
    loading,
    retry,
    invalidate,
    received,
  };
}
