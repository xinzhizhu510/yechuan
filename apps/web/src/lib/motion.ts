import { usePreferredReducedMotion } from "@vueuse/core";
import { onScopeDispose, watch, type ObjectDirective } from "vue";

// JS 入场和 shadcn-vue 的 CSS 过渡共用一组毫秒值。
const durations = {
  document: 120,
  layout: 150,
  page: 180,
  workspace: 180,
  panel: 200,
};
export const skeletonDelay = 200;
type Entrance = Exclude<keyof typeof durations, "panel">;
const running = new Map<HTMLElement, Animation>();
let reduced = false;

function stop(element: HTMLElement) {
  running.get(element)?.cancel();
  running.delete(element);
}

export function useMotionPreferences() {
  for (const [name, ms] of Object.entries(durations))
    document.documentElement.style.setProperty("--motion-" + name, ms + "ms");
  const preference = usePreferredReducedMotion();
  function stopAll() {
    for (const element of running.keys()) stop(element);
  }
  watch(
    preference,
    (value) => {
      reduced = value === "reduce";
      if (reduced) stopAll();
    },
    { immediate: true },
  );
  onScopeDispose(stopAll);
}

// 只处理已经替换好的新内容。快速连点时取消上一帧，不排队、不保留旧视图。
function enter(element: HTMLElement, preset: Entrance = "page") {
  stop(element);
  if (reduced || !element.animate) return;
  const frames =
    preset === "workspace"
      ? [
          { opacity: 0.45, transform: "translateY(4px)" },
          { opacity: 1, transform: "none" },
        ]
      : [{ opacity: 0.55 }, { opacity: 1 }];
  const animation = element.animate(frames, {
    duration: durations[preset],
    easing: "cubic-bezier(0, 0, 0.2, 1)",
  });
  running.set(element, animation);
  animation.onfinish = animation.oncancel = () => {
    if (running.get(element) === animation) running.delete(element);
  };
}

export const vMotion: ObjectDirective<
  HTMLElement,
  string | number | boolean | null | undefined,
  "change",
  Entrance
> = {
  mounted(element, { arg, modifiers }) {
    if (!modifiers.change) enter(element, arg);
  },
  updated(element, { arg, value, oldValue }) {
    if (!Object.is(value, oldValue)) enter(element, arg);
  },
  beforeUnmount: stop,
};
