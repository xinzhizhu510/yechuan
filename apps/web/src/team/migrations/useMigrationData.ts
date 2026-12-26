import {
  computed,
  onScopeDispose,
  ref,
  shallowRef,
  watch,
  type Ref,
} from "vue";
import { ApiError, transientFailure } from "@/api";
import { useRefresh } from "@/composables/useRefresh";
import {
  useServerPagination,
  type Page,
} from "@/composables/useServerPagination";
import { toast } from "@/lib/feedback";
import type { StorageDriver } from "../storage";
import type { useStorage } from "../useStorage";
import { migrationApi, migrationError } from "./api";
import { active, opposite, type Job, type Preview } from "./model";

export type Context = {
  opened: Ref<boolean>;
  page: () => string | undefined;
  storage: ReturnType<typeof useStorage>;
  navigate: (id?: string, replace?: boolean) => void;
};

export function useMigrationData(
  { opened, page, storage, navigate }: Context,
  paused: () => boolean,
) {
  const source = ref<StorageDriver>("mysql");
  const preview = shallowRef<Preview>();
  const checking = ref(false),
    previewError = ref("");
  const activeId = ref("");
  const job = shallowRef<Job>();
  const loading = ref(false),
    jobError = ref("");
  const visible = computed(() => opened.value && page() !== undefined);
  // 列表和配置页跟踪全站活动任务，详情页优先展示用户选择的历史任务。
  const target = computed(() => (opened.value ? page() || activeId.value : ""));
  let previewRequest: AbortController | undefined;
  let detailRequest: AbortController | undefined;
  let retryDetail = false;

  function handleAccess(error: unknown) {
    if (!(error instanceof ApiError)) return false;
    if (error.status === 401 || error.status === 403) {
      storage.deny(error);
      return true;
    }
    if (error.status === 404 && error.code === "migration_not_found") {
      job.value = undefined;
      if (activeId.value === target.value) activeId.value = "";
      if (page()) navigate("", true);
      toast.error("找不到该迁移任务，已重新读取任务列表。");
      void history.load();
      void check();
      return true;
    }
    return false;
  }

  function authorized<T>(
    read: (url: string, signal: AbortSignal) => Promise<Page<T>>,
  ) {
    return async (url: string, signal: AbortSignal) => {
      try {
        return await read(url, signal);
      } catch (error) {
        if (!signal.aborted) handleAccess(error);
        throw error;
      }
    };
  }
  const history = useServerPagination(
    () => (visible.value ? migrationApi.historyPath : ""),
    authorized(migrationApi.history),
    toast.error,
    undefined,
    migrationError,
  );
  const failures = useServerPagination(
    () =>
      visible.value && page() && job.value?.id === page() && job.value?.failed
        ? migrationApi.failuresPath(job.value.id)
        : "",
    authorized(migrationApi.failures),
    toast.error,
    () => job.value?.failed ?? 0,
    migrationError,
  );

  async function check(both = false, requested = source.value) {
    if (!opened.value) return;
    previewRequest?.abort();
    const { signal } = (previewRequest = new AbortController());
    const from = source.value;
    checking.value = true;
    if (preview.value?.source !== from) {
      preview.value = undefined;
      previewError.value = "";
    }
    try {
      const [plan, reverse] = await Promise.all([
        migrationApi.preview(from, signal),
        both || requested !== from
          ? migrationApi.preview(opposite(from), signal)
          : undefined,
      ]);
      if (signal.aborted || from !== source.value) return;
      const initial = !preview.value;
      preview.value = plan;
      previewError.value = "";
      const last = activeId.value;
      // 预览和详情可能并发返回。已确认执行中的任务，等详情给出终态再解锁写操作。
      activeId.value =
        plan.activeId ||
        reverse?.activeId ||
        (job.value && active(job.value) ? job.value.id : "");
      if (
        !initial &&
        last !== activeId.value &&
        visible.value &&
        !history.loading.value
      )
        void history.load();
      // 预览版本与已保存配置不一致时，先同步默认去向，再允许管理员确认。
      if (
        storage.saved.value &&
        (plan.version !== storage.saved.value.version ||
          (last && !activeId.value))
      )
        void storage.read();
      return requested === from ? plan : reverse;
    } catch (error) {
      if (signal.aborted || handleAccess(error)) return;
      if (!transientFailure(error)) preview.value = undefined;
      if (preview.value && !previewError.value)
        toast.error("存量刷新失败，已保留上次预览。");
      previewError.value = migrationError(error);
    } finally {
      if (!signal.aborted) checking.value = false;
    }
  }

  function stopReads() {
    previewRequest?.abort();
    detailRequest?.abort();
    checking.value = loading.value = false;
  }

  function update(result: Job, submitted = false) {
    const wasActive =
      activeId.value === result.id ||
      (job.value?.id === result.id && active(job.value));
    const previous = job.value;
    retryDetail = false;
    job.value = result;
    jobError.value = "";
    if (active(result)) {
      activeId.value = result.id;
      if (submitted) void history.load();
    } else if (wasActive || submitted) {
      // 只有任务状态能判定结束，处理进度达到 100% 时服务端可能仍在收尾。
      if (activeId.value === result.id) activeId.value = "";
      void check(true);
      void storage.read();
      void history.load();
      // 失败数变化时分页监听会自动刷新。终态数量未变时也复查一次，保留当前页。
      if (
        page() === result.id &&
        result.failed &&
        previous?.id === result.id &&
        previous.failed === result.failed &&
        !failures.loading.value
      )
        void failures.load();
    }
  }

  async function readJob() {
    const id = target.value;
    if (!id || loading.value) return;
    const { signal } = (detailRequest = new AbortController());
    loading.value = true;
    try {
      const result = await migrationApi.detail(id, signal);
      if (signal.aborted || id !== target.value) return;
      update(result);
      return true;
    } catch (error) {
      if (signal.aborted || id !== target.value || handleAccess(error)) return;
      retryDetail = transientFailure(error);
      if (!retryDetail) job.value = undefined;
      if (job.value && !jobError.value)
        toast.error("进度刷新失败，已保留上次进度。");
      jobError.value = migrationError(error);
      return false;
    } finally {
      if (!signal.aborted) loading.value = false;
    }
  }

  watch(
    target,
    (id) => {
      detailRequest?.abort();
      retryDetail = false;
      loading.value = false;
      jobError.value = "";
      if (job.value?.id === id) return;
      job.value = undefined;
      if (id) void readJob();
    },
    { immediate: true },
  );

  watch(
    opened,
    (shown) => {
      if (shown) {
        void check();
        return;
      }
      stopReads();
      job.value = preview.value = undefined;
      activeId.value = jobError.value = previewError.value = "";
      source.value = "mysql";
    },
    { immediate: true },
  );
  onScopeDispose(stopReads);
  watch(visible, (shown, previous) => {
    if (opened.value && shown !== previous && !checking.value) void check();
  });
  useRefresh(async () => {
    if (
      !paused() &&
      target.value &&
      !loading.value &&
      (retryDetail || (job.value && active(job.value)))
    )
      return readJob();
  }, 1500);
  // 其他管理员也可以发起任务。没有正在跟踪的进度时，低频检查全站占用情况。
  useRefresh(async () => {
    if (
      !opened.value ||
      paused() ||
      checking.value ||
      (job.value && active(job.value))
    )
      return;
    return !!(await check());
  }, 15000);

  function refresh() {
    void storage.read();
    void check();
    void history.load();
    if (target.value) void readJob();
    if (job.value?.failed) void failures.load();
  }
  return {
    source,
    preview,
    checking,
    previewError,
    activeId,
    job,
    loading,
    jobError,
    history,
    failures,
    check,
    readJob,
    refresh,
    update,
    stopReads,
    handleAccess,
  };
}
