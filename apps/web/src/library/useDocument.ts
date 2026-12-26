import { computed, onScopeDispose, ref, shallowRef, watch } from "vue";
import { bookSession } from "@/spaces/memory";
import { useEventListener } from "@vueuse/core";
import { nodeApi } from "./api";
import {
  ApiError,
  message,
  transientFailure,
  writeResultUnknown,
  type Book,
} from "@/api";
import { toast } from "@/lib/feedback";
import type { Document, Entry } from "./model";
import type { Draft, DraftBridge } from "@/ai/types";

import { draftKey, lookup, keep, clearDrafts } from "@/editor/drafts";

type FailureContext = "action" | "dialog" | "refresh";

// 切换时重新读取授权后的正文，保留每个标签的编辑状态与光标，不缓存其它文档正文。
export function useDocument(
  book: Book,
  userId: string,
  remember: (id: string, push: boolean) => void,
  refresh: () => void,
  catalogStale: () => boolean,
) {
  const entries = shallowRef<Entry[]>([]);
  const current = shallowRef<Document>();
  const failedRead = ref("");
  const title = ref(""),
    body = ref("");
  const editing = ref(false),
    busy = ref(false),
    saving = ref(false),
    problem = ref(""),
    writeReview = ref(""),
    saveError = ref(""),
    titleError = ref(""),
    refreshFailed = ref(false),
    stale = ref(false);
  const conflict = shallowRef<Document>();
  const local = ref(false),
    recovering = ref(false),
    uploading = ref(false);
  const edited = new Set<string>();
  const key = (id: string) => draftKey(userId, book.id, id);
  const mayEdit = book.role !== "reader" && !book.archived;
  if (!mayEdit) clearDrafts(userId, book.id);
  const memory = bookSession(userId, book);
  // 仅在目录重新授权后展示仍有访问权的标签。
  const ids = ref<string[]>(memory.ids);
  watch(
    ids,
    (value) => {
      memory.ids = value;
    },
    { deep: true, flush: "sync" },
  );
  const tabs = computed(() =>
    ids.value.flatMap((id) =>
      entries.value.filter((n) => n.id === id && !n.deleted),
    ),
  );
  const dirty = computed(
    () =>
      !!current.value &&
      (title.value !== current.value.title ||
        body.value !== current.value.body),
  );
  const controller = new AbortController();
  const { signal } = controller;
  const nodes = nodeApi(book.id, signal);
  function forget(id: string) {
    keep(key(id));
    updateEntries(entries.value.filter((entry) => entry.id !== id));
    if (current.value?.id === id) display();
  }
  async function read(id: string, version?: number) {
    try {
      return await nodes.read(id, version);
    } catch (e) {
      // 目录与正文分两次读取，期间文档可能已移除。只撤下失效目标，不影响其他已打开的文档。
      if (
        !signal.aborted &&
        version === undefined &&
        e instanceof ApiError &&
        e.code === "node_not_found"
      ) {
        forget(id);
      }
      throw e;
    }
  }
  function updateEntries(list: Entry[]) {
    entries.value = list;
    // 失权或被删除的标签不能在目录恢复后重新出现，编辑标记也随标签移除。
    const live = list.filter((n) => n.kind === "doc" && !n.deleted);
    const visible = new Set(live.map((n) => n.id));
    ids.value = ids.value.filter((id) => visible.has(id));
    for (const id of edited) if (!visible.has(id)) edited.delete(id);
    return live;
  }
  function display(doc?: Document, edit = false, push = false) {
    failedRead.value = "";
    if (current.value && editing.value && ids.value.includes(current.value.id))
      edited.add(current.value.id);
    recovering.value = false;
    local.value = false;
    current.value = doc;
    title.value = doc?.title ?? "";
    body.value = doc?.body ?? "";
    conflict.value = undefined;
    titleError.value = "";
    saveError.value = "";
    stale.value = false;
    editing.value = !!doc && mayEdit && (edit || edited.has(doc.id));
    if (doc && mayEdit) {
      const pending = lookup(key(doc.id));
      if (
        pending &&
        (doc.body !== pending.body || doc.title !== pending.title)
      ) {
        title.value = pending.title;
        body.value = pending.body;
        conflict.value = doc;
        recovering.value = true;
        editing.value = true;
      }
    }
    if (doc && !ids.value.includes(doc.id)) ids.value.push(doc.id);
    if (!signal.aborted) remember(doc?.id ?? "", push);
  }
  function failure(e: unknown, context?: FailureContext) {
    if (signal.aborted) return;
    if (e instanceof ApiError && [401, 403, 404].includes(e.status)) {
      if (
        e.code === "book_not_found" ||
        e.code === "space_not_found" ||
        e.status === 401 ||
        e.code === "node_forbidden"
      ) {
        clearDrafts(userId, book.id);
        updateEntries([]);
        display();
      }
      refresh();
      if (e.status === 401) return;
    } else if (context === "refresh" && current.value) {
      if (!refreshFailed.value)
        toast.error("文集刷新失败，已保留上次内容。请重新加载后再操作。");
      refreshFailed.value = true;
      return;
    }
    // 普通操作失败不应污染正文的读取状态。冲突和可能已写入的操作需先复核，不能直接重发。
    if (context === "dialog" && e instanceof ApiError) {
      if (e.code === "version_conflict") {
        writeReview.value = e.message;
        return;
      }
      if (writeResultUnknown(e)) {
        writeReview.value = "无法确认当前状态，请重新加载并核对操作结果。";
        return;
      }
    }
    if (context === "action" || context === "dialog") {
      toast.error(message(e));
      return;
    }
    problem.value = message(e);
  }
  function revisionDenied(e: ApiError, id: string) {
    if (e.code === "node_not_found") forget(id);
    failure(e, "action");
  }
  async function reload(target?: string, edit = false, searchHit = false) {
    ++poll;
    const list = await nodes.list();
    if (signal.aborted) return;
    const live = updateEntries(list);
    // 新目录已不再包含旧正文时，后续读取失败也不能继续展示它。
    if (current.value && !ids.value.includes(current.value.id)) display();
    const requested = live.find((n) => n.id === target);
    // 搜索目标失效时不能将命中行定位到另一篇文档。
    const selected = searchHit
      ? requested
      : (requested ?? live.find((n) => n.id === ids.value.at(-1)) ?? live[0]);
    if (target && !requested && !searchHit) {
      if (selected) toast.error("原文档已移除或无权访问。");
      else problem.value = "原文档已移除或无权访问。";
    }
    if (!selected) {
      display();
      refreshFailed.value = false;
      editing.value = false;
      return;
    }
    const doc = await read(selected.id);
    if (signal.aborted) return;
    display(doc, edit);
    refreshFailed.value = false;
    if (searchHit && !conflict.value) editing.value = false;
    stale.value = false;
  }
  async function reloadAfterWrite(target?: string, edit = false) {
    try {
      await reload(target, edit);
      return !signal.aborted;
    } catch (e) {
      // 写入已经完成。只提供重新读取入口，避免把刷新失败误判成提交失败。
      failure(e, "refresh");
      return false;
    }
  }
  let timer: ReturnType<typeof setTimeout> | undefined;
  let inFlight: Promise<boolean> | undefined;
  async function saveChecked(
    id: string,
    update: Pick<Document, "version" | "title" | "body">,
  ) {
    try {
      return await nodes.save(id, update);
    } catch (e) {
      if (signal.aborted || !writeResultUnknown(e)) throw e;
      // 请求超时不代表写入失败。只读回已授权的草稿核对，避免重复保存或覆盖期间的新输入。
      let latest: Document;
      try {
        latest = await read(id);
      } catch (error) {
        if (!signal.aborted && transientFailure(error))
          refreshFailed.value = true;
        throw error;
      }
      if (signal.aborted) throw e;
      if (
        latest.version === update.version + 1 &&
        latest.title === update.title &&
        latest.body === update.body
      )
        return latest;
      if (latest.version !== update.version) conflict.value = latest;
      throw e;
    }
  }
  async function saveOne() {
    const doc = current.value;
    if (!doc || !dirty.value) return true;
    if (
      conflict.value ||
      signal.aborted ||
      catalogStale() ||
      refreshFailed.value
    )
      return false;
    const name = title.value.trim();
    if (!name || Array.from(name).length > 255 || /\p{Cc}/u.test(name)) {
      titleError.value = name
        ? "文档标题最多 255 个字符，不能包含控制字符。"
        : "请填写文档标题后再保存。";
      return false;
    }
    const update = {
      version: doc.version,
      title: name,
      body: body.value,
    };
    saving.value = true;
    try {
      const result = await saveChecked(doc.id, update);
      if (doc !== current.value || signal.aborted) return false;
      const next = {
        ...doc,
        title: update.title,
        body: update.body,
        version: result.version,
      };
      current.value = next;
      if (title.value.trim() === update.title) title.value = update.title;
      entries.value = entries.value.map((n) =>
        n.id === doc.id
          ? { ...n, title: next.title, version: next.version }
          : n,
      );
      problem.value = "";
      saveError.value = "";
      stale.value = false;
      return true;
    } catch (e) {
      if (signal.aborted || doc !== current.value) return false;
      if (e instanceof ApiError && e.code === "version_conflict") {
        try {
          const latest = await read(doc.id);
          if (!signal.aborted && doc === current.value) conflict.value = latest;
        } catch (err) {
          failure(err);
        }
      } else if (e instanceof ApiError && [401, 403, 404].includes(e.status)) {
        failure(e);
        if (e.code === "node_not_found" && doc === current.value)
          forget(doc.id);
      } else if (refreshFailed.value) {
        problem.value = "保存结果尚未确认，请重新加载并核对本地修改。";
      } else if (!conflict.value) {
        // 自动保存可能反复遇到同一错误。保留状态栏标记，首次失败时才发送提示。
        const reason = message(e);
        if (saveError.value !== reason) toast.error(reason);
        saveError.value = reason;
      }
      return false;
    } finally {
      saving.value = false;
    }
  }
  async function save() {
    clearTimeout(timer);
    // 串行提交，写入期间的新输入必须使用刚返回的版本。
    while (dirty.value || inFlight) {
      inFlight ??= saveOne().finally(() => {
        inFlight = undefined;
      });
      if (!(await inFlight)) return false;
    }
    return true;
  }
  function available(id: string) {
    return (
      mayEdit &&
      editing.value &&
      !signal.aborted &&
      current.value?.id === id &&
      !conflict.value &&
      !stale.value &&
      !uploading.value &&
      !busy.value &&
      !catalogStale() &&
      !refreshFailed.value
    );
  }
  function matches(draft: Draft) {
    return (
      available(draft.id) &&
      !dirty.value &&
      !saving.value &&
      current.value?.version === draft.version &&
      body.value === draft.body &&
      title.value === draft.title
    );
  }
  const changedDraft = () =>
    new Error("草稿已变化，请核对最新原文后重新预览。");
  // 仅最终采纳和撤销占用编辑锁。生成期间的编辑、自动保存仍正常进行。
  const assistant: DraftBridge = {
    matches,
    async prepare(id) {
      if (!available(id)) throw changedDraft();
      if (!(await save())) throw new Error("请先处理草稿保存问题。");
      const doc = current.value;
      if (!doc || id !== doc.id || !matches(doc)) throw changedDraft();
      return { id, version: doc.version, title: doc.title, body: doc.body };
    },
    async write(before, operation) {
      const doc = current.value;
      if (!doc || !matches(before)) throw changedDraft();
      busy.value = true;
      clearTimeout(timer);
      ++poll;
      try {
        const result = await operation(signal);
        signal.throwIfAborted();
        if (
          doc !== current.value ||
          result.id !== doc.id ||
          result.version <= doc.version
        ) {
          stale.value = true;
          throw changedDraft();
        }
        // 服务端已保存新版本。同步基准和编辑内容，让自动保存观察到同一份快照。
        const next = {
          ...doc,
          title: result.title,
          body: result.body,
          version: result.version,
        };
        if (dirty.value) {
          conflict.value = next;
          throw changedDraft();
        }
        current.value = next;
        title.value = next.title;
        body.value = next.body;
        entries.value = entries.value.map((n) =>
          n.id === doc.id
            ? { ...n, title: next.title, version: next.version }
            : n,
        );
        problem.value = "";
        return result;
      } catch (e) {
        if (!signal.aborted) {
          // 写请求断线时可能已提交。要求先刷新，不能自动重发。
          if (
            writeResultUnknown(e) ||
            (e instanceof ApiError && e.code === "version_conflict")
          )
            stale.value = true;
          if (
            e instanceof ApiError &&
            (e.code === "node_forbidden" || e.code === "space_not_found")
          )
            revisionDenied(e, doc.id);
        }
        throw e;
      } finally {
        busy.value = false;
      }
    },
    async revert(draft, original) {
      if (draft.id !== original.id || draft.undoVersion !== original.version)
        throw changedDraft();
      return assistant.write(draft, async () => {
        const result = await nodes.revert(
          draft.id,
          draft.version,
          draft.undoVersion,
        );
        return { ...original, ...result };
      });
    },
  };
  function resolve(useMine: boolean) {
    const remote = conflict.value;
    if (!remote) return;
    recovering.value = false;
    if (useMine) {
      current.value = remote;
      conflict.value = undefined;
      void save();
    } else {
      keep(key(remote.id));
      display(remote);
    }
    problem.value = "";
    entries.value = entries.value.map((n) =>
      n.id === remote.id
        ? { ...n, title: remote.title, version: remote.version }
        : n,
    );
  }
  watch(title, (value) => {
    if (value.trim()) titleError.value = "";
  });
  watch([title, body, current], () => {
    const doc = current.value;
    if (!doc || !mayEdit) return;
    if (dirty.value) {
      local.value = keep(key(doc.id), {
        version: doc.version,
        title: title.value,
        body: body.value,
      });
    } else {
      keep(key(doc.id));
      local.value = false;
      saveError.value = "";
    }
  });
  watch([title, body], () => {
    clearTimeout(timer);
    if (failedRead.value && dirty.value) {
      failedRead.value = "";
      problem.value = "";
    }
    if (editing.value && dirty.value && !conflict.value)
      timer = setTimeout(save, 1800);
  });
  useEventListener(window, "beforeunload", (e) => {
    if (dirty.value || saving.value || uploading.value) {
      e.preventDefault();
      e.returnValue = true;
    }
  });
  onScopeDispose(() => {
    clearTimeout(timer);
    controller.abort();
  });
  async function execute(task: () => Promise<void>, context?: FailureContext) {
    if (busy.value || uploading.value || conflict.value) return false;
    busy.value = true;
    failedRead.value = "";
    problem.value = "";
    try {
      if (!(await save())) return false;
      if (signal.aborted) return false;
      await task();
      return true;
    } catch (e) {
      failure(e, context);
      return false;
    } finally {
      busy.value = false;
    }
  }
  async function open(id: string, edit = false, push = true) {
    return execute(async () => {
      try {
        const doc = await read(id);
        if (signal.aborted) return;
        display(doc, edit, push);
      } catch (e) {
        // 切换失败时当前标签仍是原文档。重试必须指向本次请求的目标。
        if (!signal.aborted && transientFailure(e)) failedRead.value = id;
        throw e;
      }
    });
  }
  async function close(id: string) {
    if (ids.value.length <= 1) return;
    const index = tabs.value.findIndex((n) => n.id === id);
    if (index < 0 || tabs.value.length <= 1) return;
    if (
      id === current.value?.id &&
      !(await open((tabs.value[index - 1] ?? tabs.value[1]).id, false, false))
    )
      return;
    ids.value = ids.value.filter((t) => t !== id);
    edited.delete(id);
  }
  let poll = 0;
  async function revalidate() {
    if (busy.value || saving.value || uploading.value || document.hidden)
      return;
    const token = ++poll;
    const before = current.value;
    try {
      const list = await nodes.list();
      if (
        token !== poll ||
        signal.aborted ||
        busy.value ||
        saving.value ||
        before !== current.value
      )
        return;
      updateEntries(list);
      // 目录已恢复时，保留本地草稿。若版本变化，由显式保存触发冲突处理。
      const node = list.find((n) => n.id === before?.id && !n.deleted);
      if (before && (!node || before.version !== node.version)) {
        if (!node) {
          keep(key(before.id));
          display();
          edited.delete(before.id);
          problem.value = "文档已移除或无权访问。";
          return;
        }
        if (dirty.value) {
          refreshFailed.value = false;
          problem.value = "文档已发生变化，请先保存并核对本地修改。";
          return;
        }
        if (!editing.value) {
          // 轮询必须先检查序号和当前目标，再处理成功或失效响应。
          const doc = await nodes.read(node.id);
          if (
            token !== poll ||
            signal.aborted ||
            busy.value ||
            editing.value ||
            before !== current.value
          )
            return;
          display(doc);
        } else stale.value = true;
      } else if (before && node) current.value = { ...before, ...node };
      refreshFailed.value = false;
      return true;
    } catch (e) {
      if (
        token !== poll ||
        signal.aborted ||
        busy.value ||
        before !== current.value
      )
        return;
      if (before && e instanceof ApiError && e.code === "node_not_found")
        forget(before.id);
      failure(e, "refresh");
      return false;
    }
  }
  return {
    assistant,
    local,
    recovering,
    uploading,
    entries,
    current,
    failedRead,
    body,
    title,
    editing,
    dirty,
    problem,
    writeReview,
    saveError,
    titleError,
    refreshFailed,
    busy,
    saving,
    conflict,
    tabs,
    stale,
    nodes,
    read,
    revisionDenied,
    save,
    reload,
    reloadAfterWrite,
    resolve,
    execute,
    open,
    close,
    revalidate,
  };
}
