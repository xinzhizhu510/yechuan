import { computed, onScopeDispose, ref, shallowReactive, watch } from "vue";
import {
  ApiError,
  message,
  transientFailure,
  writeResultUnknown,
  type Book,
} from "@/api";
import { nodeApi } from "@/library/api";
import type { Document, Revision } from "@/library/model";
import { toast } from "@/lib/feedback";
import { newDraft, useCommentDrafts } from "./drafts";
import {
  commentApi,
  type Page,
  type Reply,
  type Scope,
  type State,
  type Thread,
} from "./api";

export interface CommentContext {
  book: Book;
  doc: Document;
  userId: string;
  stale: boolean;
  dirty: boolean;
}
type Detail = { thread: Thread; replies: Page<Reply> };
type Action = "create" | "reply" | "resolve" | "reopen";
type Client = ReturnType<typeof commentApi>;
const defaultPageSize = 20;

// 列表和详情各自取消过期读取。换页、换目标时清空快照，同条件刷新才能保留。
function useRead<T>(denied: (reason: unknown) => boolean) {
  const state = shallowReactive({
    data: undefined as T | undefined,
    loading: false,
    error: "",
    stale: false,
  });
  let request: AbortController | undefined;
  function clear() {
    request?.abort();
    state.loading = state.stale = false;
    state.data = undefined;
    state.error = "";
  }
  async function load(read: (signal: AbortSignal) => Promise<T>) {
    request?.abort();
    request = new AbortController();
    const { signal } = request;
    state.loading = true;
    state.error = "";
    try {
      const next = await read(signal);
      if (signal.aborted) return;
      state.data = next;
      state.stale = false;
    } catch (reason) {
      if (signal.aborted || denied(reason)) return;
      if (state.data && transientFailure(reason)) {
        if (!state.stale)
          toast.error("评论刷新失败，已保留上次结果。请重新加载后再操作。");
        state.stale = true;
      } else {
        state.data = undefined;
        state.error = message(reason);
      }
    } finally {
      if (!signal.aborted) state.loading = false;
    }
  }
  onScopeDispose(clear);
  return { state, clear, load };
}

export function useComments(props: CommentContext, invalidate: () => void) {
  const editor = computed(() => props.book.role !== "reader");
  const visible = computed(
    () =>
      !props.book.deleted &&
      !props.doc.deleted &&
      props.doc.kind === "doc" &&
      (editor.value || props.doc.published > 0),
  );
  const scope = ref<Scope | "all">(editor.value ? "internal" : "published");
  const state = ref<State | "all">("all");
  const version = computed(() =>
    scope.value === "internal" ? props.doc.version : props.doc.published,
  );
  const selected = ref("");
  const list = useRead<Page<Thread>>(denied);
  const detail = useRead<Detail>(denied);
  const history = useRead<Revision[]>(denied);
  const historyScope = ref<Scope | "all">("all");
  const historyVersion = ref(0);
  const page = ref(1);
  const replyPage = ref(1);
  const listSize = ref(defaultPageSize);
  const replySize = ref(defaultPageSize);
  const active = computed(() => (selected.value ? detail.state : list.state));
  const thread = computed(() => detail.state.data?.thread);
  const pagination = computed(() =>
    selected.value ? detail.state.data?.replies : list.state.data,
  );
  const pageCount = computed(() =>
    pagination.value
      ? Math.max(
          1,
          Math.ceil(pagination.value.total / pagination.value.pageSize),
        )
      : 1,
  );
  const saving = ref<Action>();
  const unavailable = ref("");
  const blocked = computed(
    () =>
      !visible.value ||
      !!unavailable.value ||
      props.stale ||
      !!saving.value ||
      active.value.loading ||
      active.value.stale ||
      !active.value.data,
  );
  const canManage = computed(
    () => editor.value || thread.value?.authorId === props.userId,
  );
  const cache = useCommentDrafts();
  const { drafts } = cache;
  const contextKey = computed(() =>
    [
      props.userId,
      props.book.id,
      props.book.role,
      props.doc.id,
      visible.value,
    ].join("/"),
  );
  // 每个发起范围和每条回复各有一份输入，不把内部讨论带入发布版。
  function getDraft(key: string) {
    if (!drafts.has(key)) drafts.set(key, newDraft());
    return drafts.get(key)!;
  }
  const draft = computed(() => getDraft(selected.value || scope.value));
  const needsSource = computed(
    () =>
      !selected.value &&
      (draft.value.needsReview ||
        (scope.value === "published" &&
          editor.value &&
          (props.doc.version !== props.doc.published || props.dirty) &&
          !draft.value.reviewed)),
  );
  const waitingSave = computed(
    () => !selected.value && scope.value === "internal" && props.dirty,
  );
  const readOnly = computed(
    () =>
      props.book.archived ||
      (selected.value
        ? thread.value?.state !== "open"
        : scope.value === "all" || state.value === "resolved"),
  );
  const client = (signal: AbortSignal) =>
    commentApi(props.book.id, props.doc.id, signal);
  let write: AbortController | undefined;

  function clear() {
    write?.abort();
    saving.value = undefined;
    detail.clear();
    list.clear();
    history.clear();
    historyScope.value = "all";
    historyVersion.value = 0;
    selected.value = "";
    page.value = replyPage.value = 1;
    cache.reset();
  }
  onScopeDispose(() => {
    write?.abort();
    if (cache.context?.key !== contextKey.value || !visible.value) return;
    // 请求取消无法证明服务端没有提交。重新进入时先读最新状态，禁止直接重发。
    if (saving.value) pendingVerification();
    const current = draft.value;
    if (current.content || current.verify || current.anchor) {
      cache.resume = { scope: scope.value, thread: selected.value };
    }
    for (const [key, item] of drafts) {
      if (!item.content && !item.verify && !item.anchor) drafts.delete(key);
    }
  });
  function revoke() {
    clear();
    unavailable.value = "评论权限或可见范围已变化，请重新加载。";
    invalidate();
  }
  function denied(reason: unknown) {
    if (
      !(reason instanceof ApiError) ||
      ![401, 403, 404].includes(reason.status)
    )
      return false;
    revoke();
    return true;
  }

  function loadList() {
    const filter =
      scope.value === "all"
        ? {
            scope:
              historyScope.value === "all" ? undefined : historyScope.value,
            documentVersion: historyVersion.value || undefined,
          }
        : { scope: scope.value, documentVersion: version.value };
    return list.load(async (signal) => {
      const api = client(signal);
      const query = {
        ...filter,
        state: state.value === "all" ? undefined : state.value,
        pageSize: listSize.value,
      };
      const result = await api.list({ ...query, page: page.value });
      const last = Math.max(1, Math.ceil(result.total / result.pageSize));
      if (signal.aborted || result.page <= last) return result;
      page.value = last;
      return api.list({ ...query, page: last });
    });
  }
  function loadDetail(updated?: Thread, latest = false) {
    const id = selected.value;
    const pageSize = replySize.value;
    return detail.load(async (signal) => {
      const api = client(signal);
      const current = updated ?? (await api.detail(id));
      signal.throwIfAborted();
      // 超时后回复可能并未写入。以最新回复数计算末页，防止跳到不存在的一页。
      const last = Math.max(1, Math.ceil(current.replyCount / pageSize));
      const target = latest ? last : Math.min(replyPage.value, last);
      const replies = await api.replies(id, { page: target, pageSize });
      if (!signal.aborted) replyPage.value = target;
      return { thread: current, replies };
    });
  }
  function loadHistory() {
    if (
      !editor.value ||
      !visible.value ||
      unavailable.value ||
      scope.value !== "all"
    )
      return;
    // 仅在编辑成员查看历史讨论时加载版本元数据，不读取各版本的正文。
    return history.load((signal) =>
      nodeApi(props.book.id, signal).history(props.doc.id),
    );
  }
  function filterHistory(next: unknown, version: number) {
    if (
      !editor.value ||
      scope.value !== "all" ||
      selected.value ||
      saving.value ||
      unavailable.value
    )
      return;
    if (next !== "all" && next !== "internal" && next !== "published") return;
    if (
      version !== 0 &&
      !history.state.data?.some((item) => item.version === version)
    )
      return;
    if (historyScope.value === next && historyVersion.value === version) return;
    historyScope.value = next;
    historyVersion.value = version;
    list.clear();
    page.value = 1;
    return loadList();
  }
  function reload() {
    if (saving.value || !visible.value || active.value.loading) return;
    if (props.stale || unavailable.value) invalidate();
    if (unavailable.value)
      cache.context = {
        key: contextKey.value,
        saved: props.doc.version,
        published: props.doc.published,
      };
    unavailable.value = "";
    if (selected.value) return loadDetail(undefined, draft.value.verify);
    if (scope.value === "all") void loadHistory();
    return loadList();
  }
  function filter(next: Scope | "all", status: State | "all") {
    if (
      saving.value ||
      (next === scope.value && status === state.value) ||
      (!editor.value && next !== "published")
    )
      return;
    if (next === "published" && !props.doc.published) return;
    if (next !== scope.value) {
      history.clear();
      historyScope.value = "all";
      historyVersion.value = 0;
    }
    scope.value = next;
    state.value = status;
    page.value = 1;
    list.clear();
    if (next === "all" && !history.state.data && !history.state.loading)
      void loadHistory();
    return loadList();
  }
  function openThread(id: string) {
    if (blocked.value) return;
    selected.value = id;
    replyPage.value = 1;
    return loadDetail();
  }
  function back() {
    if (saving.value) return;
    detail.clear();
    selected.value = "";
  }
  function turn(next: number) {
    if (blocked.value || next < 1 || next > pageCount.value) return;
    if (selected.value) {
      detail.clear();
      replyPage.value = next;
      return loadDetail();
    }
    list.clear();
    page.value = next;
    return loadList();
  }
  function resize(size: number) {
    if (
      blocked.value ||
      !Number.isInteger(size) ||
      size < 1 ||
      size > 100 ||
      size === pagination.value?.pageSize
    )
      return;
    if (selected.value) replySize.value = size;
    else listSize.value = size;
    return turn(1);
  }

  function resetSource(key: Scope) {
    const existing = drafts.get(key);
    if (!existing) return;
    existing.needsReview = !!(existing.content.trim() || existing.anchor);
    existing.anchor = null;
    existing.reviewed = false;
  }
  watch(
    [
      contextKey,
      () => props.doc.version,
      () => props.doc.published,
      () => props.book.archived,
    ],
    ([key, saved, published]) => {
      const previous = cache.context;
      // 同时核对挂载期间和关闭抽屉期间的版本变化。阅读者不能继续访问旧版讨论。
      if (
        !previous ||
        key !== previous.key ||
        (!editor.value && published !== previous.published)
      ) {
        const ownInput =
          key === previous?.key ? drafts.get("published")?.content : "";
        clear();
        if (ownInput) {
          const next = getDraft("published");
          next.content = ownInput;
          next.needsReview = true;
        }
        scope.value = editor.value ? "internal" : "published";
        state.value = "all";
      } else {
        if (cache.resume) {
          scope.value = cache.resume.scope;
          selected.value = cache.resume.thread;
          cache.resume = undefined;
        }
        if (saving.value) {
          write?.abort();
          saving.value = undefined;
          pendingVerification();
        }
        if (saved !== previous.saved) resetSource("internal");
        if (published !== previous.published) resetSource("published");
        if (!published && scope.value === "published") scope.value = "internal";
        const targetChanged =
          (scope.value === "internal" && saved !== previous.saved) ||
          (scope.value === "published" && published !== previous.published) ||
          (!published && !!previous.published);
        if (targetChanged) {
          page.value = 1;
          list.clear();
        }
      }
      unavailable.value = "";
      if (!visible.value) return;
      cache.context = { key, saved, published };
      if (scope.value === "all") void loadHistory();
      void loadList();
      if (selected.value) void loadDetail(undefined, draft.value.verify);
    },
    { immediate: true },
  );

  function pendingVerification() {
    draft.value.verify = true;
    draft.value.problem = "操作结果尚未确认。请核对最新讨论后再操作。";
  }
  function failure(reason: unknown, action: Action) {
    if (denied(reason)) return;
    const code = reason instanceof ApiError ? reason.code : "";
    const current = draft.value;
    if (
      code === "invalid_comment" &&
      (action === "reply" || action === "create")
    ) {
      current.invalid = message(reason);
      return;
    }
    if (code === "invalid_anchor" || code === "document_conflict") {
      current.anchor = null;
      current.needsReview = true;
      current.reviewed = false;
      current.problem = message(reason);
      if (code === "document_conflict") invalidate();
      return;
    }
    if (writeResultUnknown(reason) || code === "duplicate")
      pendingVerification();
    else if (code === "comment_conflict" || code === "comment_state") {
      current.verify = true;
      current.problem = message(reason);
    } else return toast.error(message(reason));
    // 冲突和未确认的写入仅重读。再次提交必须由用户核对后主动触发。
    if (selected.value) {
      void loadDetail(undefined, true);
    } else if (page.value !== 1) {
      page.value = 1;
      list.clear();
    }
    void loadList();
  }

  async function update(
    api: Client,
    current: Thread,
    action: Exclude<Action, "create">,
    signal: AbortSignal,
  ) {
    if (action === "reply") {
      const pageSize = replySize.value;
      const { thread: updated, reply } = await api.reply(
        current.id,
        current.version,
        draft.value.content.trim(),
      );
      if (signal.aborted) return;
      replyPage.value = Math.max(1, Math.ceil(updated.replyCount / pageSize));
      const old = detail.state.data?.replies;
      const items =
        old?.page === replyPage.value
          ? old.items.filter((item) => item.id !== reply.id)
          : [];
      detail.state.data = {
        thread: updated,
        replies: {
          page: replyPage.value,
          pageSize,
          total: updated.replyCount,
          items: [...items, reply],
        },
      };
      draft.value.content = "";
      toast.success("回复已发送");
      void loadDetail(updated);
    } else {
      const updated = await api.change(current.id, current.version, action);
      if (signal.aborted || !detail.state.data) return;
      detail.state.data = { ...detail.state.data, thread: updated };
      toast.success(action === "resolve" ? "讨论已解决" : "讨论已重新打开");
    }
  }
  async function submit(action: Action) {
    if (blocked.value || props.book.archived || draft.value.verify) return;
    if (action === "resolve" || action === "reopen") {
      if (
        !thread.value ||
        !canManage.value ||
        (action === "resolve") !== (thread.value.state === "open")
      )
        return;
    } else if (
      readOnly.value ||
      waitingSave.value ||
      needsSource.value ||
      !draft.value.content.trim()
    )
      return;
    const current = draft.value;
    current.problem = current.invalid = "";
    write = new AbortController();
    const { signal } = write;
    saving.value = action;
    try {
      if (action === "create" && !selected.value && scope.value !== "all") {
        await client(signal).create({
          scope: scope.value,
          documentVersion: version.value,
          content: current.content.trim(),
          anchor: current.anchor,
        });
        if (signal.aborted) return;
        Object.assign(current, newDraft());
        if (page.value !== 1) list.clear();
        page.value = 1;
        toast.success("讨论已发起");
      } else if (action !== "create" && thread.value)
        await update(client(signal), thread.value, action, signal);
      else return;
      if (!signal.aborted) void loadList();
    } catch (reason) {
      if (!signal.aborted) failure(reason, action);
    } finally {
      if (!signal.aborted) saving.value = undefined;
    }
  }
  return {
    scope,
    state,
    version,
    editor,
    visible,
    thread,
    selected,
    active,
    unavailable,
    blocked,
    canManage,
    draft,
    needsSource,
    waitingSave,
    readOnly,
    saving,
    pagination,
    pageCount,
    history: history.state,
    historyScope,
    historyVersion,
    filterHistory,
    loadHistory,
    threads: computed(() => list.state.data?.items),
    replies: computed(() => detail.state.data?.replies.items),
    reload,
    filter,
    openThread,
    back,
    turn,
    resize,
    submit,
    revoke,
  };
}
