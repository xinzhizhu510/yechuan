import { ref } from "vue";
import { useSubmit } from "@/team/team";
import { ApiError, writeResultUnknown, message } from "@/api";
import { toast } from "@/lib/feedback";
import { connectors } from "./api";

export function useChange(refresh: () => void) {
  const review = ref("");
  const { busy, submit } = useSubmit((error) => {
    if (writeResultUnknown(error))
      review.value =
        "提交结果尚未确认，请重新加载并核对最新状态。若连接已创建但未取得令牌，请重置令牌。";
    else if (
      error instanceof ApiError &&
      [403, 404, 409].includes(error.status)
    )
      review.value = message(error);
    else return toast.error(message(error));
    refresh();
  });
  function change(
    data: Parameters<typeof connectors.save>[0],
    saved: (result: Awaited<ReturnType<typeof connectors.save>>) => void,
  ) {
    if (review.value) return;
    return submit(async (signal) => {
      const result = await connectors.save(data, signal);
      if (signal.aborted) return;
      saved(result);
      refresh();
    });
  }
  return { change, busy, review };
}
