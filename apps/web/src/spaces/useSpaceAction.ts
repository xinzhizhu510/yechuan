import { nextTick, ref, watch } from "vue";
import { ApiError, message, writeResultUnknown } from "@/api";
import { toast } from "@/lib/feedback";
import { useSubmit } from "@/team/team";

// 列表操作使用打开弹窗时的快照。发生冲突或写入结果不确定时只能先刷新列表。
export function useSpaceAction(fields: Record<string, string> = {}) {
  const open = ref(false);
  const revision = ref(0);
  const conflict = ref("");
  const errors = ref<Record<string, string>>({});
  watch(open, (show) => {
    if (show) {
      conflict.value = "";
      errors.value = {};
    }
  });
  function invalid(id: string, text: string) {
    errors.value[id] = text;
    void nextTick(() => document.getElementById(id)?.focus());
  }
  const { busy, submit } = useSubmit((e) => {
    // 操作成功后弹窗已经关闭，此后失败的是刷新请求。
    if (!open.value || !(e instanceof ApiError)) return toast.error(message(e));
    if (fields[e.code]) return invalid(fields[e.code], e.message);
    if (
      ["space_conflict", "book_conflict", "handover_changed"].includes(e.code)
    )
      conflict.value = e.message;
    else if (writeResultUnknown(e))
      conflict.value = "操作结果待确认，请刷新列表后核对。";
    else toast.error(e.message);
  });
  return { open, revision, busy, submit, conflict, errors, invalid };
}
