import {
  computed,
  onScopeDispose,
  reactive,
  ref,
  shallowRef,
  watch,
} from "vue";
import { ApiError, message, type Book } from "@/api";
import { toast } from "@/lib/feedback";
import { searchApi } from "./api";
import type { Condition } from "./model";
import {
  candidateKey,
  confirmedRequests,
  initialReplacement,
  writable,
  type Candidate,
  type ReplacePage,
} from "./replace";

export function useReplacement(
  props: { query: Condition; books: Book[]; stale?: boolean },
  changed: () => void,
) {
  const books = computed(() => props.books.filter(writable));
  const rule = reactive(initialReplacement(props.query));
  const selectedBooks = ref<string[]>([]);
  const result = shallowRef<ReplacePage>();
  const active = ref(0);
  const current = computed(() => result.value?.items[active.value]);
  const approvals = reactive(new Set<string>());
  const submitted = reactive(new Set<string>());
  const uncertain = new Set<string>();
  let lastRule = "";
  let pageSize = 10;
  const states = reactive(new Map<string, string>());
  const loading = ref(false),
    saving = ref(false),
    problem = ref(""),
    previewError = ref(""),
    previewPage = ref(1),
    processed = ref(false);
  const pending = computed(() =>
    confirmedRequests(result.value?.items ?? [], approvals, submitted, rule),
  );
  const totalPages = computed(() =>
    result.value ? Math.ceil(result.value.total / result.value.pageSize) : 0,
  );
  const invalidBooks = computed(() =>
    selectedBooks.value.some(
      (id) => !books.value.some((book) => book.id === id),
    ),
  );
  // HTML 的 maxlength 以 UTF-16 计数，接口以 Unicode 字符计数。不能截断合法的补充平面字符。
  const findError = computed(() =>
    Array.from(rule.find).length > 256 ? "查找原文不能超过 256 个字符。" : "",
  );
  const replaceError = computed(() => {
    if (Array.from(rule.replace).length > 256)
      return "替换内容不能超过 256 个字符。";
    return rule.find && rule.find === rule.replace
      ? "替换内容与原文相同。"
      : "";
  });
  const valid = computed(
    () =>
      !!rule.find &&
      !findError.value &&
      !replaceError.value &&
      !!books.value.length &&
      !invalidBooks.value &&
      selectedBooks.value.length <= 100,
  );
  const locked = computed(() => saving.value || loading.value || !!props.stale);
  let request: AbortController | undefined;
  function reset() {
    request?.abort();
    result.value = undefined;
    approvals.clear();
    states.clear();
    loading.value = false;
    active.value = 0;
    processed.value = false;
    problem.value = previewError.value = "";
  }
  function start() {
    reset();
    pageSize = 10;
    submitted.clear();
    uncertain.clear();
    Object.assign(rule, initialReplacement(props.query));
    selectedBooks.value = props.query.bookId ? [props.query.bookId] : [];
  }
  function selectBook(id: string, value: boolean) {
    if (
      locked.value ||
      approvals.size ||
      !books.value.some((book) => book.id === id)
    )
      return;
    const visible = selectedBooks.value.filter((v) =>
      books.value.some((b) => b.id === v),
    );
    // 移除最后一本时不能静默扩大范围。搜索全部文集必须点击“使用全部”。
    if (!value && visible.length <= 1) return;
    selectedBooks.value = value
      ? [...visible, id]
      : visible.filter((v) => v !== id);
  }
  function review(item: Candidate, checked: boolean) {
    if (
      locked.value ||
      item !== current.value ||
      !item.token ||
      item.blocked ||
      states.has(candidateKey(item))
    )
      return;
    if (checked) approvals.add(candidateKey(item));
    else approvals.delete(candidateKey(item));
  }
  watch([rule, selectedBooks], reset, { flush: "sync" });
  watch(
    () =>
      books.value
        .map((b) => [b.id, b.role, b.visibility, b.version].join("/"))
        .sort()
        .join(","),
    () => {
      // 已显示的差异可能包含刚失去权限的草稿。取消本轮任务，不能把失效范围自动扩大为全部。
      const applying = saving.value;
      reset();
      saving.value = false;
      if (applying) changed();
      problem.value = applying
        ? "可编辑范围发生变化，已停止后续操作。请核对已写入版本。"
        : "可编辑范围发生变化，请重新选择文集并预览。";
    },
    { flush: "sync" },
  );
  onScopeDispose(() => request?.abort());
  async function preview(page = 1, size = pageSize) {
    if (!valid.value || locked.value || approvals.size) return;
    reset();
    // 分页和重新预览时保留已处理记录，替换词中含原词时尤其不能重复执行。
    const signature = JSON.stringify(rule);
    if (signature !== lastRule) {
      submitted.clear();
      uncertain.clear();
    }
    lastRule = signature;
    request = new AbortController();
    const { signal } = request;
    previewPage.value = page;
    pageSize = size;
    loading.value = true;
    try {
      const next = await searchApi.preview(
        { ...rule, bookIds: [...selectedBooks.value], page, pageSize },
        signal,
      );
      if (signal.aborted) return;
      if (
        next.total &&
        !next.items.length &&
        page > Math.ceil(next.total / next.pageSize)
      ) {
        loading.value = false;
        return void preview(Math.ceil(next.total / next.pageSize));
      }
      result.value = next;
      for (const item of next.items) {
        const key = candidateKey(item);
        if (submitted.has(key))
          states.set(
            key,
            uncertain.has(key) ? "保存结果未知，请核对版本" : "本次已处理",
          );
      }
    } catch (e) {
      if (!signal.aborted) previewError.value = message(e);
    } finally {
      if (!signal.aborted) loading.value = false;
    }
  }
  async function apply() {
    if (!valid.value || locked.value || !pending.value.length) return;
    const batch = pending.value;
    const controller = new AbortController();
    request = controller;
    const { signal } = controller;
    saving.value = true;
    problem.value = "";
    let saved = 0,
      replacements = 0;
    try {
      // 每篇单独事务。只有明确冲突时继续其它文档，网络状态未知时停止，绝不自动重放。
      for (const input of batch) {
        if (signal.aborted) return;
        // 不打断正在写入的单篇请求。范围复核失败后暂停后续写入，等待重新确认。
        if (props.stale) {
          problem.value = "列表刷新失败，已停止后续操作。请重新加载后核对。";
          break;
        }
        const key = input.bookId + "/" + input.nodeId;
        // 先记下在途文档，权限变动中断请求时，结果未知的写入也不能直接重放。
        submitted.add(key);
        uncertain.add(key);
        try {
          const { version, count } = await searchApi.apply(input, signal);
          if (signal.aborted) return;
          saved++;
          replacements += count;
          uncertain.delete(key);
          states.set(key, "已存为草稿 v" + version + " · " + count + " 处");
        } catch (e) {
          if (signal.aborted) return;
          if (
            e instanceof ApiError &&
            e.status >= 400 &&
            e.status < 500 &&
            e.status !== 408
          ) {
            submitted.delete(key);
            uncertain.delete(key);
          }
          if (
            e instanceof ApiError &&
            (e.status === 403 || e.status === 404 || e.status === 401)
          ) {
            result.value = undefined;
            problem.value =
              "文档已移除或权限已变化，已停止后续操作。请重新预览。";
            break;
          }
          if (
            e instanceof ApiError &&
            e.status === 409 &&
            e.code === "version_conflict"
          ) {
            states.set(key, "版本已变化，请重新预览");
            continue;
          }
          if (e instanceof ApiError && e.code === "replace_preview") {
            // 预览凭据可能一起过期，撤下整批可确认项，避免继续提交旧凭据。
            result.value = undefined;
            problem.value = message(e);
            break;
          }
          // 首篇就被明确拒绝时没有写入，不需要显示整批待核对的报告。
          if (input === batch[0] && !uncertain.has(key)) {
            toast.error(message(e));
            return;
          }
          states.set(key, uncertain.has(key) ? "保存结果待核对" : "未保存");
          problem.value =
            message(e) + " 已停止后续操作，请核对版本后重新预览。";
          break;
        }
      }
    } finally {
      if (!signal.aborted) {
        saving.value = false;
        approvals.clear();
      }
    }
    processed.value = true;
    const summary =
      "已保存 " + saved + " 篇草稿，共修改 " + replacements + " 处";
    if (saved === batch.length) toast.success(summary);
    else {
      // 部分写入时保留逐篇核对入口和汇总，不再同时弹出一条成功提示。
      const reason = problem.value || "版本已变化，请重新预览。";
      problem.value =
        summary +
        "，另有 " +
        (batch.length - saved) +
        " 篇未确认成功。" +
        reason;
    }
    const next =
      result.value?.items.findIndex(
        (item) => !submitted.has(candidateKey(item)) && !item.blocked,
      ) ?? -1;
    if (next >= 0) active.value = next;
    changed();
  }
  return {
    rule,
    books,
    selectedBooks,
    invalidBooks,
    selectBook,
    result,
    current,
    active,
    approvals,
    states,
    pending,
    totalPages,
    valid,
    findError,
    replaceError,
    loading,
    saving,
    locked,
    problem,
    previewError,
    previewPage,
    processed,
    start,
    reset,
    preview,
    apply,
    review,
  };
}
