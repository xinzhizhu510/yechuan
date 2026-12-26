import { computed, inject, provide, type InjectionKey } from "vue";
import { useLocalStorage } from "@vueuse/core";

const layoutKey: InjectionKey<ReturnType<typeof createLayout>> =
  Symbol("工作区布局");
export const widths = { compact: "紧凑", normal: "标准", wide: "加宽" };
type Width = keyof typeof widths;

function createLayout(account: () => string) {
  // 只存用户主动选择的布局选项，不跨账号复用目录、文档或搜索内容。
  const key = (field: string) => () =>
    "yechuan:layout:" + account() + ":" + field;
  const options = { writeDefaults: false, flush: "sync" as const };
  const sidebar = useLocalStorage(key("sidebar"), true, options);
  const outline = useLocalStorage(key("outline"), true, options);
  const left = useLocalStorage<Width>(key("left"), "normal", options);
  const right = useLocalStorage<Width>(key("right"), "normal", options);
  const bookLayout = useLocalStorage<"grid" | "list">(
    key("books"),
    "grid",
    options,
  );
  const sidebarWidth = computed(
    () =>
      ({
        compact: "14rem",
        normal: "min(18rem, 33vw)",
        wide: "min(22rem, 36vw)",
      })[left.value],
  );
  const outlineWidth = computed(
    () =>
      ({
        compact: "w-56",
        normal: "w-68",
        wide: "w-80",
      })[right.value],
  );
  return {
    sidebar,
    outline,
    left,
    right,
    sidebarWidth,
    outlineWidth,
    bookLayout,
  };
}

export function provideWorkspacePreferences(account: () => string) {
  provide(layoutKey, createLayout(account));
}
export function useWorkspacePreferences() {
  return inject(layoutKey)!;
}
export function useOutlinePreference() {
  return useWorkspacePreferences().outline;
}
