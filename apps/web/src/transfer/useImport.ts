import {
  computed,
  onScopeDispose,
  ref,
  shallowRef,
  watch,
  type Ref,
} from "vue";
import { toast } from "@/lib/feedback";
import { ApiError, message, type Book } from "@/api";
import { transferApi } from "./api";
import { fileProblem, validName, type Preview, type Report } from "./model";

export function useImport(
  open: Ref<boolean>,
  books: () => Book[],
  refresh: () => void,
  stale: () => boolean,
) {
  const file = shallowRef<File>();
  const preview = shallowRef<Preview>();
  const result = shallowRef<Report>();
  const name = ref("");
  const question = ref(false);
  const uncertain = ref("");
  const fileError = ref("");
  const nameError = ref("");
  const pending = ref<"preview" | "confirm">();
  const report = computed(() => result.value ?? preview.value?.report);
  let request: AbortController | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let expiresAt = 0;
  let ownerSeen = false;
  function stop() {
    request?.abort();
    clearTimeout(timer);
    question.value = false;
    pending.value = undefined;
  }
  function reset() {
    stop();
    ownerSeen = false;
    file.value = preview.value = result.value = undefined;
    uncertain.value = fileError.value = nameError.value = name.value = "";
  }
  function denied() {
    reset();
    open.value = false;
    toast.error("权限已变化，请在工作台重新确认文集。");
    refresh();
  }
  watch(open, (active) => (active ? reset() : stop()));
  watch(books, (next) => {
    if (!open.value || !result.value) return;
    const book = next.find((b) => b.id === result.value?.bookId);
    if (book?.role === "owner" && !book.deleted) ownerSeen = true;
    else if (book || ownerSeen) denied();
  });
  watch(name, () => (nameError.value = ""));
  onScopeDispose(stop);

  function choose(files?: FileList | null) {
    if (pending.value || !files?.length) return;
    reset();
    fileError.value =
      files.length > 1 ? "请每次选择一个文集文件。" : fileProblem(files[0]);
    if (!fileError.value) file.value = files[0];
  }
  function expire() {
    if (
      !open.value ||
      !preview.value ||
      pending.value === "confirm" ||
      uncertain.value
    )
      return;
    clearTimeout(timer);
    preview.value = undefined;
    question.value = false;
    nameError.value = "";
    toast.error("预览已失效，请重新预览后再导入。");
  }
  async function inspect() {
    if (
      stale() ||
      !open.value ||
      !file.value ||
      fileError.value ||
      pending.value ||
      preview.value ||
      result.value ||
      uncertain.value
    )
      return;
    nameError.value = "";
    request = new AbortController();
    const { signal } = request;
    pending.value = "preview";
    try {
      const next = await transferApi.preview(file.value, signal);
      if (signal.aborted) return;
      preview.value = next;
      // 同一文件超时后重做预览，保留用户修正过的书名。
      if (!name.value.trim()) name.value = next.report.name;
      expiresAt = Date.now() + 15 * 60 * 1000;
      timer = setTimeout(expire, expiresAt - Date.now());
    } catch (e) {
      if (signal.aborted) return;
      if (e instanceof ApiError && [401, 403].includes(e.status))
        return denied();
      if (
        e instanceof ApiError &&
        ["invalid_archive", "archive_limit"].includes(e.code)
      )
        fileError.value = e.message;
      else toast.error(message(e));
    } finally {
      if (!signal.aborted) pending.value = undefined;
    }
  }
  async function confirm(accepted = false) {
    if (
      stale() ||
      !open.value ||
      !file.value ||
      !preview.value ||
      pending.value ||
      result.value ||
      uncertain.value
    )
      return;
    if (Date.now() >= expiresAt) return expire();
    if (!validName(name.value)) {
      nameError.value = "文集名称需为 1 至 120 个字符，不能包含控制字符。";
      return;
    }
    if (!accepted && preview.value.report.issues.length) {
      question.value = true;
      return;
    }
    question.value = false;
    nameError.value = "";
    request = new AbortController();
    const { signal } = request;
    pending.value = "confirm";
    try {
      const success = await transferApi.confirm(
        file.value,
        preview.value.token,
        name.value,
        signal,
      );
      if (signal.aborted) return;
      clearTimeout(timer);
      file.value = preview.value = undefined;
      result.value = success;
      toast.success("文集已导入");
      refresh();
    } catch (e) {
      if (signal.aborted) return;
      if (e instanceof ApiError) {
        if ([401, 403].includes(e.status)) return denied();
        if (e.code === "import_preview_expired") {
          pending.value = undefined;
          expire();
          return;
        }
        if (
          e.status > 0 &&
          e.status < 500 &&
          e.status !== 408 &&
          e.code !== "duplicate"
        ) {
          // 预览刚好到期时由 finally 提示重新预览，避免同时显示两条错误。
          if (Date.now() >= expiresAt) return;
          if (e.code === "import_name_conflict") nameError.value = e.message;
          else toast.error(message(e));
          return;
        }
      }
      // 提交中断后可能已完成写入。回工作台核对，不能自动重放创建文集的请求。
      clearTimeout(timer);
      uncertain.value =
        e instanceof ApiError && e.code === "duplicate" && e.message
          ? e.message
          : "尚未确认导入结果，请先返回工作台核对新文集和迁移报告。";
      refresh();
    } finally {
      if (!signal.aborted) {
        pending.value = undefined;
        // 确认期间定时器不会打断写入，明确失败后补做过期检查。
        if (Date.now() >= expiresAt) expire();
      }
    }
  }
  return {
    file,
    fileError,
    preview,
    result,
    report,
    pending,
    name,
    uncertain,
    nameError,
    question,
    choose,
    inspect,
    confirm,
    denied,
    reset,
  };
}
