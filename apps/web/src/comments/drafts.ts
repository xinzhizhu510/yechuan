import {
  inject,
  onScopeDispose,
  provide,
  reactive,
  watch,
  type InjectionKey,
} from "vue";
import type { Anchor, Scope } from "./api";

export function newDraft() {
  return {
    content: "",
    anchor: null as Anchor | null,
    reviewed: false,
    needsReview: false,
    invalid: "",
    problem: "",
    verify: false,
  };
}

interface Context {
  key: string;
  saved: number;
  published: number;
}

export function createCommentDrafts() {
  const drafts = reactive(new Map<string, ReturnType<typeof newDraft>>());
  return {
    drafts,
    context: undefined as Context | undefined,
    resume: undefined as { scope: Scope | "all"; thread: string } | undefined,
    reset() {
      drafts.clear();
      this.context = undefined;
      this.resume = undefined;
    },
  };
}
const key: InjectionKey<ReturnType<typeof createCommentDrafts>> =
  Symbol("comment-drafts");

// 只让同一文档的抽屉、右栏和编辑模式共享未发送的输入。讨论与回复始终重新授权读取。
export function provideCommentDrafts(
  docId: () => string | undefined,
  retained?: ReturnType<typeof createCommentDrafts>,
) {
  const cache = retained ?? createCommentDrafts();
  provide(key, cache);
  // 切回空间前已经复核文集，讨论面板会在挂载时再次核对文档、角色和版本。
  watch(
    docId,
    (_, previous) => {
      if (previous) cache.reset();
    },
    { flush: "sync" },
  );
  if (!retained) onScopeDispose(() => cache.reset());
}

export function useCommentDrafts() {
  return inject(key, createCommentDrafts, true);
}
