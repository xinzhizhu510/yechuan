import { computed, onScopeDispose, ref, shallowRef, watch } from "vue";
import { useRefresh } from "@/composables/useRefresh";
import { ApiError, message, transientFailure, writeResultUnknown } from "@/api";
import { toast } from "@/lib/feedback";
import { sameMarkdownLayout } from "@/workspace";
import { assistantApi } from "./api";
import {
  adoption,
  AssistantFieldError,
  makeInput,
  newChoice,
  newPrompt,
  drafting,
  formatting,
  translating,
  type Prompt,
  type Choice,
} from "./model";
import type {
  Adoption,
  AssistAction,
  Availability,
  Draft,
  DraftBridge,
  EditorTarget,
  MergedDraft,
  Preview,
  Suggestion,
} from "./types";

type Stage = "input" | "preview" | "writing" | "result" | "compare";
type Start = { action: AssistAction; target: EditorTarget };
export interface AssistantProps {
  bookId: string;
  nodeId: string;
  title: string;
  start: Start;
  bridge: DraftBridge;
  capture: () => EditorTarget;
  forceDrawer: boolean;
  remoteChanged: boolean;
  locked: boolean;
}
type Pending = {
  input: Suggestion["input"];
  preview: Preview;
  original: Draft;
  target: EditorTarget;
  fields: Prompt;
};
type Complete = Pending & Suggestion;
type Job = "loading" | "preview" | "generate" | "plan" | "apply";

export function useAssistant(
  props: AssistantProps,
  adopted: (draft: MergedDraft, original: Draft) => void,
  denied: () => void,
) {
  const api = assistantApi(props.bookId, props.nodeId);
  const target = shallowRef(props.start.target);
  const form = ref(newPrompt(props.start.action, target.value, props.title));
  const status = shallowRef<Availability>();
  const stage = ref<Stage>("input");
  const busy = ref<Job>();
  const loadError = ref("");
  const stale = ref(false);
  const fieldError = shallowRef<AssistantFieldError>();
  const unconfirmed = ref(false);
  const versionConflict = ref(false);
  const pending = shallowRef<Pending>();
  const history = shallowRef<Complete[]>([]);
  const result = shallowRef<Complete>();
  const choice = ref<Choice>();
  const plan = shallowRef<{ request: Adoption; draft: MergedDraft }>();
  watch(
    [
      () => form.value.topic,
      () => form.value.instruction,
      () => form.value.previous,
      () => form.value.style,
      () => choice.value?.overwrite,
      () => choice.value?.mode,
      () => choice.value?.selected,
    ],
    () => (fieldError.value = undefined),
  );
  const text = ref(""),
    bytes = ref(0);
  const wide = ref(drafting(props.start.action));
  const drawer = computed(
    () => props.forceDrawer || wide.value || stage.value === "compare",
  );
  const outdated = computed(() => {
    const base =
      stage.value === "input"
        ? undefined
        : stage.value === "preview" || stage.value === "writing"
          ? pending.value
          : result.value;
    return (
      versionConflict.value ||
      unconfirmed.value ||
      props.remoteChanged ||
      (!!base && !props.locked && !props.bridge.matches(base.original))
    );
  });
  let controller: AbortController | undefined;
  let checking: AbortController | undefined;
  let disposed = false;
  function stop() {
    if (busy.value === "apply") return;
    controller?.abort();
    controller = undefined;
    busy.value = undefined;
    text.value = "";
    bytes.value = 0;
    if (stage.value === "writing") stage.value = "preview";
  }
  onScopeDispose(() => {
    disposed = true;
    controller?.abort();
    checking?.abort();
  });
  function clearResults() {
    pending.value = undefined;
    history.value = [];
    plan.value = undefined;
    result.value = undefined;
    choice.value = undefined;
    fieldError.value = undefined;
    stage.value = "input";
  }
  function chooseAction(action: AssistAction, focus = target.value) {
    if (busy.value) return;
    target.value = focus;
    const next = newPrompt(action, focus, props.title);
    if (drafting(action) && drafting(form.value.action)) {
      next.topic = form.value.topic;
      next.template = form.value.template;
      next.notes = form.value.notes;
      next.references = form.value.references;
    }
    form.value = next;
    pending.value = undefined;
    plan.value = undefined;
    fieldError.value = undefined;
    stage.value = "input";
    wide.value = drafting(action);
  }
  function selectTarget() {
    const next = props.capture();
    target.value = next;
    form.value.scope = newPrompt(form.value.action, next, props.title).scope;
    pending.value = undefined;
    plan.value = undefined;
    stage.value = "input";
    fieldError.value = undefined;
  }
  function enabled(a: AssistAction) {
    return (
      !!status.value?.actions.includes(a) &&
      (a === "normalize" || status.value.service.enabled)
    );
  }
  function updateStatus(data: Availability, notify = true) {
    stale.value = false;
    const old = status.value?.service;
    const changed =
      old &&
      (old.revision !== data.service.revision ||
        old.enabled !== data.service.enabled);
    status.value = data;
    if (changed) {
      clearResults();
      target.value = props.capture();
      form.value = newPrompt("normalize", target.value, props.title);
      if (notify) toast.error("服务配置已变更，请重新选择操作并核对材料。");
    }
    if (!enabled(form.value.action)) chooseAction("normalize");
    if (!data.service.enabled) wide.value = false;
  }
  function statusFailure(e: unknown) {
    if (e instanceof ApiError && [401, 403, 404].includes(e.status)) {
      clearResults();
      if (e.status !== 401) denied();
      return;
    }
    if (status.value && transientFailure(e)) {
      if (!stale.value) toast.error("助手状态刷新失败，请重新加载后再操作。");
      stale.value = true;
      return;
    }
    clearResults();
    status.value = undefined;
    loadError.value = message(e);
  }
  function failure(e: unknown, job: Job) {
    if (job === "loading") return statusFailure(e);
    if (e instanceof AssistantFieldError) {
      fieldError.value = e;
      return;
    }
    if (e instanceof ApiError) {
      if (e.code === "version_conflict") {
        versionConflict.value = true;
        return;
      } else if (job === "apply" && writeResultUnknown(e)) {
        // 采纳可能已创建新草稿，必须先重新读取原文，不能重复提交。
        unconfirmed.value = true;
        return;
      } else if (e.code.startsWith("ai_reference_")) {
        clearResults();
        form.value.references = [];
      } else if (
        ["ai_confirmation_changed", "ai_policy_changed"].includes(e.code) ||
        e.code.endsWith("_disabled")
      ) {
        clearResults();
        form.value = newPrompt("normalize", target.value, props.title);
        void refreshStatus(false);
      } else if ([401, 403, 404].includes(e.status)) {
        clearResults();
        if (e.status !== 401) denied();
        return;
      }
    }
    toast.error(message(e));
  }
  async function run(job: Job, fn: (signal: AbortSignal) => Promise<void>) {
    if (busy.value || disposed || (stale.value && job !== "loading")) return;
    checking?.abort();
    const task = new AbortController();
    controller = task;
    busy.value = job;
    loadError.value = "";
    fieldError.value = undefined;
    try {
      await fn(task.signal);
    } catch (e) {
      if (task.signal.aborted || disposed) return;
      if (stage.value === "writing") stage.value = "preview";
      failure(e, job);
    } finally {
      if (controller === task) {
        busy.value = undefined;
        controller = undefined;
        text.value = "";
        bytes.value = 0;
      }
    }
  }
  function load() {
    return run("loading", async (signal) => {
      const data = await api.status(signal);
      signal.throwIfAborted();
      busy.value = undefined;
      updateStatus(data);
    });
  }
  async function refreshStatus(notify = true) {
    if (disposed || !status.value || (checking && !checking.signal.aborted))
      return;
    const check = new AbortController();
    checking = check;
    try {
      const data = await api.status(check.signal);
      if (check.signal.aborted || disposed || busy.value) return;
      updateStatus(data, notify);
      return true;
    } catch (e) {
      if (check.signal.aborted || disposed) return;
      statusFailure(e);
      return false;
    } finally {
      if (checking === check) checking = undefined;
    }
  }
  useRefresh(async () => {
    if (!busy.value) return refreshStatus();
  }, 30000);
  void load();
  watch(
    () => props.start,
    (s) => {
      if (busy.value) return;
      chooseAction(enabled(s.action) ? s.action : "normalize", s.target);
    },
  );
  function preview() {
    return run("preview", async (signal) => {
      const focus = target.value;
      if (focus.body !== props.capture().body)
        throw new Error("正文有变化，请重新获取选区和光标。");
      const fields: Prompt = {
        ...form.value,
        references: form.value.references.map((r) => ({ ...r })),
      };
      const input = makeInput(
        fields,
        focus,
        status.value!.version,
        status.value!.limits.instruction,
      );
      const original = await props.bridge.prepare(props.nodeId);
      signal.throwIfAborted();
      if (original.body !== focus.body)
        throw new Error("保存时正文已变化，请重新获取选区和光标。");
      input.version = original.version;
      const data = await api.preview(input, signal);
      signal.throwIfAborted();
      pending.value = { input, original, preview: data, target: focus, fields };
      stage.value = "preview";
    });
  }
  function generate() {
    const p = pending.value;
    if (!p || !props.bridge.matches(p.original)) return;
    if (p.preview.expiresAt * 1000 <= Date.now()) {
      back();
      toast.error("发送预览已过期，请重新预览。");
      return;
    }
    return run("generate", async (signal) => {
      stage.value = "writing";
      const data = await api.generate(
        p.input,
        p.preview.previewToken,
        signal,
        (delta, n) => {
          if (!signal.aborted) {
            text.value = delta;
            bytes.value = n;
          }
        },
      );
      signal.throwIfAborted();
      const item = { ...p, result: data, references: p.fields.references };
      history.value = [item, ...history.value].slice(0, 3);
      show(item);
    });
  }
  function show(item: Complete) {
    result.value = item;
    pending.value = undefined;
    choice.value = newChoice(item);
    target.value = item.target;
    form.value = { ...item.fields, references: item.references.slice() };
    stage.value = "result";
    fieldError.value = undefined;
  }
  function revise(outline = false) {
    const item = result.value;
    if (!item) return;
    const candidate = item.result.candidate;
    const previous =
      candidate.body || candidate.summary || candidate.titles?.join("\n") || "";
    form.value = {
      ...item.fields,
      style: translating(item.fields) ? "translate" : item.fields.style,
      references: item.references.slice(),
      instruction: "",
    };
    if (outline) {
      form.value.action = "generate";
      form.value.previous = "";
      form.value.notes = previous;
    } else if (!formatting(form.value.action)) {
      form.value.previous = previous;
    }
    stage.value = "input";
    fieldError.value = undefined;
  }
  function compare() {
    const item = result.value;
    if (!item || !choice.value || !props.bridge.matches(item.original)) return;
    return run("plan", async (signal) => {
      const request = adoption(item, choice.value!);
      const draft = await api.plan(request, signal);
      signal.throwIfAborted();
      if (
        draft.id !== props.nodeId ||
        draft.undoVersion !== item.original.version
      )
        throw new Error("草稿版本已变化，请重新核对原文。");
      // 以服务端最终合并的整篇草稿为准，选区两侧的标记也可能影响排版。
      // 候选与采纳凭证绑定，不在浏览器里修补已签发的内容。
      if (
        request.mode === "replace" &&
        translating(item.fields) &&
        !sameMarkdownLayout(item.original.body, draft.body)
      )
        throw new Error(
          "译文改变了原文的 Markdown 格式，未替换原文。请重新生成，或选择「插到原文后」。",
        );
      plan.value = { request, draft };
      stage.value = "compare";
    });
  }
  function apply() {
    const item = result.value;
    const saved = plan.value;
    if (!item || !saved || !props.bridge.matches(item.original)) return;
    return run("apply", async (signal) => {
      // 只提交已对照的同一份计划，写操作不随抽屉的展示状态重试。
      const draft = await props.bridge.write(item.original, (scope) =>
        api.apply(saved.request, AbortSignal.any([signal, scope])),
      );
      signal.throwIfAborted();
      adopted({ ...draft, undoVersion: item.original.version }, item.original);
    });
  }
  function back() {
    if (stage.value === "compare") {
      stage.value = "result";
      plan.value = undefined;
    } else {
      pending.value = undefined;
      stage.value = "input";
    }
    fieldError.value = undefined;
  }
  return {
    form,
    stage,
    status,
    loadError,
    stale,
    fieldError,
    unconfirmed,
    wide,
    drawer,
    outdated,
    versionConflict,
    busy,
    history,
    pending,
    result,
    choice,
    plan,
    text,
    bytes,
    target,
    stop,
    load,
    chooseAction,
    selectTarget,
    preview,
    generate,
    show,
    revise,
    compare,
    apply,
    back,
  };
}
