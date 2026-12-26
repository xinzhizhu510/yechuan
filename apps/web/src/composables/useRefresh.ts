import { shallowRef } from "vue";
import { useEventListener, useTimeoutPoll } from "@vueuse/core";

// 窗口重新获得焦点与定时刷新共用同一个读任务。失败延长间隔，主动重试不受影响。
export function useRefresh(
  read: () => Promise<boolean | void>,
  interval: number,
) {
  const delay = shallowRef(interval);
  let running = false;
  async function refresh() {
    if (running || document.hidden) return;
    running = true;
    try {
      const success = await read();
      if (success !== undefined)
        delay.value = success ? interval : Math.min(120000, delay.value * 2);
    } finally {
      running = false;
    }
  }
  useTimeoutPoll(refresh, delay);
  useEventListener(window, "focus", refresh);
}
