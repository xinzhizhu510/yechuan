import { computed, onScopeDispose, ref, shallowRef, watch } from "vue";
import { ApiError, writeResultUnknown } from "@/api";
import { toast } from "@/lib/feedback";
import { migrationApi, migrationError } from "./api";
import { active, canCancel, canStart, type Confirmation } from "./model";
import { useMigrationData, type Context } from "./useMigrationData";

export function useMigrations(context: Context) {
  const { opened, page, storage, navigate } = context;
  const confirmation = shallowRef<Confirmation>();
  const writing = ref(false);
  const uncertain = ref("");
  const conflict = ref("");
  const paused = () => !!confirmation.value || writing.value;
  const data = useMigrationData(context, paused);
  const { activeId, preview, previewError, checking, job, jobError, history } =
    data;
  let request: AbortController | undefined;
  const saveBlocked = computed(
    () =>
      !preview.value ||
      !!previewError.value ||
      !!activeId.value ||
      !!uncertain.value ||
      writing.value,
  );
  const ready = computed(
    () =>
      !saveBlocked.value &&
      !checking.value &&
      !storage.pending.value &&
      !storage.stale.value &&
      !!preview.value &&
      storage.saved.value?.version === preview.value.version &&
      preview.value.configured,
  );
  const startAllowed = computed(
    () => ready.value && !!preview.value && canStart(preview.value),
  );
  const retryAllowed = computed(
    () =>
      ready.value &&
      !!job.value &&
      !jobError.value &&
      !active(job.value) &&
      job.value.failed > 0,
  );
  const cancelAllowed = computed(
    () =>
      !writing.value &&
      !uncertain.value &&
      !!job.value &&
      !jobError.value &&
      canCancel(job.value),
  );
  const canAcknowledge = computed(
    () =>
      !history.unavailable.value &&
      !checking.value &&
      !!preview.value &&
      !previewError.value &&
      !jobError.value &&
      !data.loading.value,
  );

  async function ask(action: Confirmation["action"]) {
    if (!opened.value || paused() || page() === undefined) return;
    conflict.value = "";
    if (action === "start") {
      if (startAllowed.value && preview.value)
        confirmation.value = { action, preview: preview.value };
      return;
    }
    const current = job.value;
    if (!current || page() !== current.id) return;
    if (action === "cancel") {
      if (cancelAllowed.value) confirmation.value = { action, job: current };
      return;
    }
    if (!retryAllowed.value) return;
    // 历史任务可能与当前预览方向相反。重试必须先按原方向读取最新配置版本。
    const plan = await data.check(false, current.source);
    if (
      !plan ||
      !opened.value ||
      page() !== current.id ||
      job.value?.id !== current.id
    )
      return;
    if (activeId.value) {
      navigate(activeId.value, true);
      return;
    }
    if (
      !retryAllowed.value ||
      !canStart(plan) ||
      plan.version !== storage.saved.value?.version
    ) {
      toast.error(
        !plan.totalFiles
          ? "原位置已无可迁移的文件。"
          : "存储配置已变化，请刷新后重新核对。",
      );
      return;
    }
    confirmation.value = { action, job: current, preview: plan };
  }

  async function confirm() {
    const input = confirmation.value;
    if (!input || writing.value || !opened.value) return;
    if (input.action === "cancel" && !cancelAllowed.value) {
      confirmation.value = undefined;
      toast.error("任务状态已变化，请核对最新进度。");
      return;
    }
    const origin = page();
    data.stopReads();
    writing.value = true;
    const { signal } = (request = new AbortController());
    try {
      const result = await migrationApi.submit(input, signal);
      if (signal.aborted) return;
      data.update(result, true);
      if (page() === origin && result.id !== origin)
        navigate(result.id, !!origin);
      toast.success(
        input.action !== "cancel"
          ? "迁移任务已受理。"
          : result.status === "cancelled"
            ? "迁移任务已取消。"
            : "已提交取消请求，请查看任务状态。",
      );
    } catch (error) {
      if (signal.aborted || data.handleAccess(error)) return;
      const code = error instanceof ApiError ? error.code : "";
      // 写入中断时不能假定任务未创建。先查询历史和进度，禁止自动生成新操作号重放。
      if (writeResultUnknown(error) || code === "duplicate") {
        uncertain.value =
          migrationError(error) + " 请核对任务记录和进度，确认操作结果。";
        void history.reset();
      } else {
        if (code === "storage_conflict")
          conflict.value =
            "存储配置已更新，请核对最新的存储位置和迁移范围后重新确认。";
        else toast.error(migrationError(error));
        void history.load();
      }
      void storage.read();
      if (job.value) void data.readJob();
      void data.check().then((plan) => {
        if (
          !signal.aborted &&
          code === "migration_busy" &&
          plan?.activeId &&
          page() === origin
        )
          navigate(plan.activeId, !!origin);
      });
    } finally {
      if (!signal.aborted) {
        writing.value = false;
        confirmation.value = undefined;
      }
    }
  }

  watch(page, () => {
    conflict.value = "";
    if (!writing.value) confirmation.value = undefined;
  });
  watch(opened, (shown) => {
    if (shown) return;
    request?.abort();
    confirmation.value = undefined;
    writing.value = false;
    conflict.value = "";
    uncertain.value = "";
  });
  onScopeDispose(() => request?.abort());

  return {
    ...data,
    saveBlocked,
    startAllowed,
    retryAllowed,
    cancelAllowed,
    confirmation,
    writing,
    uncertain,
    conflict,
    canAcknowledge,
    ask,
    confirm,
  };
}
export type MigrationState = ReturnType<typeof useMigrations>;
