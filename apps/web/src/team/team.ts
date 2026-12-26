import { nextTick, onScopeDispose, ref } from "vue";
import { message, type Book, type Role } from "@/api";
import { toast } from "@/lib/feedback";

export const roles: Record<Role, string> = {
  owner: "所有者",
  admin: "管理员",
  editor: "编辑者",
  reader: "阅读者",
};
export const scopeNames: Record<Book["visibility"], string> = {
  private: "仅负责人",
  members: "指定成员",
  team: "团队全员可读",
};
export const scopeHelp = {
  private: "只有所有者可以访问这本文集。",
  members: "只有受邀成员可以访问，所有目录和文档沿用文集权限。",
  team: "整个团队都能阅读已发布的文档，可另行授权编辑者和管理员。",
};

export function focusInvalid(formId: string) {
  void nextTick(() =>
    document
      .getElementById(formId)
      ?.querySelector<HTMLElement>('[aria-invalid="true"]:not(:disabled)')
      ?.focus(),
  );
}

export function useSubmit(onError?: (reason: unknown) => void) {
  const busy = ref(false);
  let request: AbortController | undefined;
  let active = true;
  function cancel() {
    request?.abort();
    busy.value = false;
  }
  onScopeDispose(() => {
    active = false;
    cancel();
  });
  async function submit(action: (signal: AbortSignal) => Promise<void>) {
    if (!active || busy.value) return;
    request = new AbortController();
    const { signal } = request;
    busy.value = true;
    try {
      await action(signal);
    } catch (e) {
      if (signal.aborted) return;
      // 字段校验、版本冲突和待核对的写入由调用方接管，普通失败只通知一次。
      if (onError) onError(e);
      else toast.error(message(e));
    } finally {
      if (!signal.aborted) busy.value = false;
    }
  }
  return { busy, submit, cancel };
}
