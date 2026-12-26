import {
  computed,
  onScopeDispose,
  ref,
  shallowRef,
  watch,
  type Ref,
} from "vue";
import { toast } from "@/lib/feedback";
import { ApiError, message, writeResultUnknown } from "@/api";
import { storageApi } from "./api";
import {
  driverNames,
  emptyCredentials,
  storageErrors,
  storageForm,
  storageRequest,
  type StorageErrors,
  type StorageSettings,
} from "./storage";

export function useStorage(open: Ref<boolean>, recheck: () => void) {
  const saved = shallowRef<StorageSettings>();
  const form = ref(storageForm());
  const pending = ref<"read" | "test" | "save">();
  const problem = ref("");
  const attempted = ref(false);
  const stale = ref(false);
  const review = ref(false);
  const disabled = computed(
    () => !!pending.value || stale.value || review.value,
  );
  const errors = computed<StorageErrors>(() =>
    saved.value && attempted.value
      ? storageErrors(saved.value, form.value)
      : {},
  );
  let request: AbortController | undefined;

  function reset() {
    request?.abort();
    saved.value = undefined;
    form.value = storageForm();
    pending.value = undefined;
    problem.value = "";
    stale.value = review.value = attempted.value = false;
  }

  watch(
    open,
    (shown) => {
      if (shown) {
        reset();
        void read();
      } else request?.abort();
    },
    { immediate: true },
  );
  onScopeDispose(reset);

  watch(
    () => form.value.replaceCredentials,
    (replace) => {
      if (!replace) Object.assign(form.value, emptyCredentials());
      attempted.value = false;
    },
  );
  watch(
    () => form.value.driver,
    () => {
      attempted.value = false;
    },
  );

  function deny(error: ApiError) {
    reset();
    open.value = false;
    if (error.status === 403) {
      toast.error(
        error.code === "forbidden"
          ? "当前账号无权管理文件存储。"
          : message(error),
      );
      recheck();
    }
  }
  function failed(error: unknown) {
    if (error instanceof ApiError) {
      if (error.status === 401 || error.status === 403) {
        deny(error);
        return;
      }
      // 写入超时后可能已提交。先复查当前状态，不自动重放请求。
      if (pending.value === "save" && writeResultUnknown(error)) {
        stale.value = true;
        problem.value = "保存结果尚未确认，请重新加载后核对。";
        return;
      }
      if (error.status === 409 && saved.value) {
        stale.value = true;
        problem.value = message(error);
        return;
      }
    }
    if (pending.value !== "read") {
      toast.error(message(error));
    } else if (!saved.value) {
      problem.value = message(error);
    } else {
      // 迁移进度可能触发多次刷新，复查失败时保留输入和重新加载入口。
      if (!stale.value) toast.error("存储配置刷新失败，请重新加载后再操作。");
      stale.value = true;
    }
  }

  async function read() {
    if (!open.value || pending.value) return;
    request = new AbortController();
    const { signal } = request;
    pending.value = "read";
    try {
      const current = await storageApi.read(signal);
      if (signal.aborted) return;
      const draft = form.value;
      // 迁移结束可能锁定 COS 位置。复查配置时保留未提交的草稿，包括隐藏的凭据。
      const previous = saved.value;
      const original = storageForm(previous);
      const edited =
        previous &&
        (Object.keys(original) as (keyof typeof original)[]).some(
          (key) => original[key] !== draft[key],
        );
      const changed =
        previous &&
        (previous.version !== current.version ||
          previous.locationLocked !== current.locationLocked);
      review.value = review.value || stale.value || !!(edited && changed);
      if (
        review.value &&
        current.credentialsSet &&
        !saved.value?.credentialsSet &&
        (draft.secretId || draft.secretKey || draft.sessionToken)
      ) {
        draft.replaceCredentials = true;
      }
      saved.value = current;
      stale.value = false;
      if (!review.value && !edited) form.value = storageForm(current);
      problem.value = "";
    } catch (error) {
      if (!signal.aborted) failed(error);
    } finally {
      if (!signal.aborted) pending.value = undefined;
    }
  }

  function resolve(keep: boolean) {
    const current = saved.value;
    if (!current) return;
    if (!keep) form.value = storageForm(current);
    else if (current.locationLocked) {
      form.value.bucket = current.bucket;
      form.value.region = current.region;
    }
    review.value = false;
    attempted.value = false;
  }

  async function submit(action: "test" | "save") {
    if (!open.value || !saved.value || disabled.value) return;
    attempted.value = true;
    problem.value = "";
    if (Object.keys(errors.value).length) return;
    const input = storageRequest(saved.value, form.value);
    pending.value = action;
    request = new AbortController();
    const { signal } = request;
    try {
      if (action === "test") {
        if (input.driver !== "cos") return;
        const result = await storageApi.test(input, signal);
        if (signal.aborted) return;
        if (result.ok)
          toast.success("连接正常，已验证写入、读取和删除，未更改配置。");
        else toast.error("连接测试失败，请检查存储配置。");
      } else {
        const current = await storageApi.save(input, signal);
        if (signal.aborted) return;
        form.value = storageForm(current);
        saved.value = current;
        open.value = false;
        toast.success(
          "设置已保存，新文件将写入" + driverNames[current.driver] + "。",
        );
      }
    } catch (error) {
      if (!signal.aborted) failed(error);
    } finally {
      if (!signal.aborted) pending.value = undefined;
    }
  }

  return {
    saved,
    form,
    pending,
    problem,
    errors,
    disabled,
    stale,
    review,
    read,
    deny,
    resolve,
    submit,
    reset,
  };
}
