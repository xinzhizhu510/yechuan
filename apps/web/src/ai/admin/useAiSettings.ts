import {
  computed,
  onMounted,
  onScopeDispose,
  reactive,
  ref,
  shallowRef,
} from "vue";
import { ApiError, message, transientFailure, writeResultUnknown } from "@/api";
import { toast } from "@/lib/feedback";
import { useSpaces } from "@/spaces/context";
import { focusInvalid, useSubmit } from "@/team/team";
import {
  aiAdmin,
  type ModelSettings,
  type PlatformPolicy,
  type ProbeResult,
} from "./api";

export const formId = "ai-settings";
const limitFields = [
  { key: "dailyLimit", label: "每日上限", min: 0, max: 100_000_000 },
  { key: "monthlyLimit", label: "每月上限", min: 0, max: 100_000_000 },
  { key: "concurrency", label: "全站并发上限", min: 1, max: 1000 },
] as const;
type Operation = "load" | "save" | "clear" | "probe";
type ServiceField = "endpoint" | "model" | "apiKey";
type InputKey = ServiceField | (typeof limitFields)[number]["key"];
const providerFields: Record<string, ServiceField> = {
  invalid_ai_endpoint: "endpoint",
  invalid_ai_model: "model",
  ai_key_required: "apiKey",
  invalid_ai_key: "apiKey",
};
function validAddress(value: string) {
  if (
    !/^https:\/\//i.test(value) ||
    !/^[!-~]{1,1024}$/.test(value) ||
    /[?#%@]/.test(value)
  )
    return false;
  try {
    const { pathname, hostname } = new URL(value);
    return (
      !!hostname &&
      (pathname === "/" || /\/(v1|chat\/completions)\/?$/.test(pathname))
    );
  } catch {
    return false;
  }
}

export function useAiSettings(platform: boolean) {
  const { refresh } = useSpaces();
  const limits = platform ? limitFields : limitFields.slice(0, 2);
  const saved = shallowRef<ModelSettings | PlatformPolicy>();
  const service = computed(() =>
    saved.value && "endpoint" in saved.value ? saved.value : undefined,
  );
  const form = reactive({
    enabled: false,
    endpoint: "",
    model: "",
    apiKey: "",
    dailyLimit: 0 as number | string,
    monthlyLimit: 0 as number | string,
    concurrency: 1 as number | string,
  });
  const requiredKey = computed(
    () =>
      !service.value?.keyConfigured ||
      service.value.endpoint !== form.endpoint.trim(),
  );
  const dirty = computed(() => {
    const s = saved.value;
    if (!s) return false;
    if (
      s.enabled !== form.enabled ||
      String(s.dailyLimit) !== String(form.dailyLimit) ||
      String(s.monthlyLimit) !== String(form.monthlyLimit)
    )
      return true;
    return "concurrency" in s
      ? String(s.concurrency) !== String(form.concurrency)
      : !!form.apiKey ||
          s.endpoint !== form.endpoint.trim() ||
          s.model !== form.model.trim();
  });
  const issues = ref<Partial<Record<InputKey, string>>>({});
  const probe = shallowRef<ProbeResult>();
  const stale = ref(false);
  const loadError = ref("");
  const verification = ref("");
  const operation = ref<Operation>("load");
  const confirm = ref(false);
  const { busy, submit } = useSubmit((cause) => {
    confirm.value = false;
    const task = operation.value;
    if (cause instanceof ApiError) {
      if (
        [401, 404].includes(cause.status) ||
        (cause.status === 403 &&
          (task !== "probe" || cause.code === "ai_forbidden"))
      ) {
        // 收到明确撤权信号即丢弃服务资料，外层刷新角色后撤下无权入口。
        saved.value = undefined;
        form.apiKey = form.model = form.endpoint = "";
        probe.value = undefined;
        loadError.value = message(cause);
        if (cause.status !== 401)
          void refresh().catch(() => {
            loadError.value = "权限已变更，暂时无法刷新空间，请重新加载。";
          });
        return;
      }
      if (task === "save" && providerFields[cause.code]) {
        issues.value = { [providerFields[cause.code]]: message(cause) };
        focusInvalid(formId);
        return;
      }
    }
    if (task === "load") {
      if (saved.value && transientFailure(cause)) {
        if (!stale.value) toast.error("刷新失败，暂时保留当前设置。");
        stale.value = true;
      } else {
        saved.value = undefined;
        form.apiKey = form.model = form.endpoint = "";
        probe.value = undefined;
        loadError.value = message(cause);
      }
      return;
    }
    if (cause instanceof ApiError) {
      if (cause.code === "ai_disabled" || cause.status === 409) {
        stale.value = true;
        verification.value =
          cause.code === "ai_disabled"
            ? "平台已关闭 AI 服务，请重新加载设置。"
            : message(cause);
        return;
      }
      if (cause.code === "ai_member_disabled")
        return toast.error(
          "当前成员的 AI 写作权限已关闭，请先在团队成员中调整权限。",
        );
      if (cause.status === 429 || cause.code === "ai_key_unavailable")
        return toast.error(message(cause));
    }
    // 断网时写入或计费可能已经发生。只重新读取配置，不自动重放操作。
    if (task === "probe") {
      if (cause instanceof ApiError && [0, 408, 504].includes(cause.status))
        verification.value = message(cause) + " 请先在 AI 用量中核对本次调用。";
      else toast.error(message(cause));
    } else if (writeResultUnknown(cause)) {
      stale.value = true;
      verification.value = "保存结果尚未确认，请重新加载并核对设置。";
    } else toast.error(message(cause));
  });
  const blocked = computed(() => busy.value || stale.value);
  const canProbe = computed(
    () =>
      !!service.value?.platformEnabled &&
      service.value.keyConfigured &&
      !dirty.value &&
      !blocked.value,
  );
  function accept(data: ModelSettings | PlatformPolicy) {
    saved.value = data;
    stale.value = false;
    verification.value = "";
    issues.value = {};
    probe.value = undefined;
    form.enabled = data.enabled;
    form.dailyLimit = data.dailyLimit;
    form.monthlyLimit = data.monthlyLimit;
    form.apiKey = "";
    if ("concurrency" in data) form.concurrency = data.concurrency;
    else {
      form.endpoint = data.endpoint;
      form.model = data.model;
    }
  }
  function load() {
    if (busy.value) return;
    operation.value = "load";
    loadError.value = "";
    void submit(async (signal) => {
      const data = platform
        ? await aiAdmin.getPolicy(signal)
        : await aiAdmin.getSettings(signal);
      if (!signal.aborted) accept(data);
    });
  }
  function valid() {
    const result: typeof issues.value = {};
    for (const f of limits) {
      const n = form[f.key];
      if (
        !String(n).trim() ||
        !Number.isInteger(Number(n)) ||
        Number(n) < f.min ||
        Number(n) > f.max
      )
        result[f.key] = "请输入 " + f.min + " 至 " + f.max + " 之间的整数。";
    }
    if (!platform) {
      if (!validAddress(form.endpoint.trim()))
        result.endpoint = "请填写公网 HTTPS 服务地址，不含账号、参数或片段。";
      if (!/^[!-~]{1,128}$/.test(form.model.trim()))
        result.model = "请填写 1 至 128 个可见 ASCII 字符的模型名。";
      if (requiredKey.value && !form.apiKey)
        result.apiKey = "首次配置或更改服务地址时，请填写密钥。";
      else if (form.apiKey && !/^[!-~]{1,4096}$/.test(form.apiKey))
        result.apiKey = "请填写原始密钥，不含空格和 Bearer 前缀。";
    }
    issues.value = result;
    if (Object.keys(result).length) {
      focusInvalid(formId);
      return false;
    }
    return true;
  }
  function request(task: Exclude<Operation, "load">) {
    if (blocked.value || !saved.value) return;
    if (task === "save" && (!dirty.value || !valid())) return;
    if (task === "probe" && !canProbe.value) return;
    operation.value = task;
    const destinationChanged =
      service.value &&
      (requiredKey.value || service.value.model !== form.model.trim());
    if (
      task === "save" &&
      form.enabled === saved.value.enabled &&
      !(form.enabled && destinationChanged)
    )
      execute();
    else confirm.value = true;
  }
  function execute() {
    const initial = saved.value;
    if (blocked.value || !initial || operation.value === "load") return;
    const task = operation.value;
    const version = initial.version;
    verification.value = "";
    void submit(async (signal) => {
      if (task === "probe") {
        probe.value = undefined;
        const result = await aiAdmin.probe(version, signal);
        if (signal.aborted) return;
        confirm.value = false;
        probe.value = result;
        toast.success("模型连接成功");
        return;
      }
      const common = {
        enabled: form.enabled,
        version,
        dailyLimit: Number(form.dailyLimit),
        monthlyLimit: Number(form.monthlyLimit),
      };
      const data =
        task === "clear"
          ? await aiAdmin.clearSettings(version, signal)
          : platform
            ? await aiAdmin.savePolicy(
                { ...common, concurrency: Number(form.concurrency) },
                signal,
              )
            : await aiAdmin.saveSettings(
                {
                  ...common,
                  endpoint: form.endpoint.trim(),
                  model: form.model.trim(),
                  apiKey: form.apiKey || undefined,
                },
                signal,
              );
      if (signal.aborted) return;
      accept(data);
      confirm.value = false;
      toast.success(
        task === "clear"
          ? "模型配置已清除"
          : platform
            ? "AI 服务策略已保存"
            : "AI 模型设置已保存",
      );
    });
  }
  onMounted(load);
  onScopeDispose(() => {
    form.apiKey = "";
  });
  return {
    limits,
    saved,
    service,
    form,
    issues,
    requiredKey,
    dirty,
    probe,
    operation,
    confirm,
    blocked,
    stale,
    canProbe,
    busy,
    loadError,
    verification,
    load,
    request,
    execute,
  };
}
