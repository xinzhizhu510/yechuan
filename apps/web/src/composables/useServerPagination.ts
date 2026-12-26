import { computed, ref, shallowRef, watch } from "vue";
import { transientFailure } from "../api.ts";

export type Page<T> = {
  items: T[];
  total: number;
  page: number;
  pageSize: number;
};
type Request<T> = (path: string, signal: AbortSignal) => Promise<Page<T>>;

// 列表只保存最后一次服务端返回的页。空地址表示页面已关闭或当前不可访问。
export function useServerPagination<T>(
  source: () => string,
  read: Request<T>,
  notify: (error: string) => void,
  revision?: () => number,
  describeError?: (error: unknown) => string,
) {
  const rows = shallowRef<T[]>([]),
    total = ref(0),
    page = ref(1),
    pageSize = ref(20);
  const pageCount = computed(() =>
    Math.max(1, Math.ceil(total.value / pageSize.value)),
  );
  const keyword = ref(""),
    loading = ref(false),
    error = ref(""),
    refreshError = ref(false);
  const unavailable = computed(
    () => loading.value || !!error.value || refreshError.value,
  );
  let applied = "",
    lastKey = "",
    controller: AbortController | undefined;
  function clear() {
    rows.value = [];
    total.value = 0;
    refreshError.value = false;
    lastKey = "";
  }
  function key(path: string, p: number) {
    const params = new URLSearchParams({
      page: String(p),
      pageSize: String(pageSize.value),
    });
    if (applied) params.set("keyword", applied);
    return path + "?" + params;
  }
  async function load() {
    controller?.abort();
    error.value = "";
    const path = source();
    if (!path) {
      loading.value = false;
      clear();
      return;
    }
    const { signal } = (controller = new AbortController());
    loading.value = true;
    let url = key(path, page.value);
    if (lastKey !== url) clear();
    try {
      let result = await read(url, signal);
      // 删除末页最后一条后回退，保持页码和总数来自同一份授权快照。
      while (!signal.aborted && result.page > 1) {
        const last = Math.max(1, Math.ceil(result.total / result.pageSize));
        if (result.page <= last) break;
        url = key(path, last);
        result = await read(url, signal);
      }
      if (signal.aborted) return;
      refreshError.value = false;
      lastKey = url;
      page.value = result.page;
      pageSize.value = result.pageSize;
      rows.value = result.items;
      total.value = result.total;
    } catch (reason) {
      if (signal.aborted) return;
      const status = (reason as { status?: number })?.status;
      const denied = status === 401 || status === 403 || status === 404;
      if (lastKey === url && transientFailure(reason)) {
        if (!refreshError.value)
          notify("刷新失败，暂时保留上次结果。请重新加载后再操作。");
        refreshError.value = true;
      } else {
        clear();
        error.value = denied
          ? "访问权限已变更，请关闭后重新打开。"
          : (describeError?.(reason) ?? "无法获取列表，请稍后重新加载。");
      }
    } finally {
      if (!signal.aborted) loading.value = false;
    }
  }
  watch(
    [source, () => revision?.()],
    ([path], previous, cleanup) => {
      if (previous?.[0] !== path) {
        keyword.value = applied = "";
        page.value = 1;
        pageSize.value = 20;
      }
      void load();
      cleanup(() => controller?.abort());
    },
    { immediate: true },
  );
  function search() {
    applied = keyword.value.trim();
    page.value = 1;
    return load();
  }
  function reset() {
    keyword.value = "";
    return search();
  }
  function changePage(next: number) {
    if (
      !Number.isInteger(next) ||
      next < 1 ||
      next > pageCount.value ||
      next === page.value
    )
      return;
    page.value = next;
    return load();
  }
  function changePageSize(size: number) {
    if (
      !Number.isInteger(size) ||
      size < 1 ||
      size > 100 ||
      size === pageSize.value
    )
      return;
    pageSize.value = size;
    page.value = 1;
    return load();
  }
  return {
    rows,
    total,
    page,
    pageCount,
    pageSize,
    keyword,
    loading,
    error,
    refreshError,
    unavailable,
    load,
    search,
    reset,
    changePage,
    changePageSize,
  };
}
