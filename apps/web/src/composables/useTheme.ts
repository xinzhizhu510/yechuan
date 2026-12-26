import { computed, inject, provide, watchEffect, type InjectionKey } from "vue";
import { useLocalStorage, usePreferredDark, useStyleTag } from "@vueuse/core";
import lightCode from "highlight.js/styles/github.css?inline";
import darkCode from "highlight.js/styles/github-dark.css?inline";

export const themeLabels = { auto: "跟随系统", light: "浅色", dark: "深色" };
type Mode = keyof typeof themeLabels;
const themeKey: InjectionKey<ReturnType<typeof createTheme>> = Symbol("主题");
function createTheme(account: () => string) {
  const mode = useLocalStorage<Mode>(
    () => "yechuan:theme:" + account(),
    "auto",
    {
      writeDefaults: false,
      flush: "sync",
    },
  );
  const systemDark = usePreferredDark();
  const dark = computed(() =>
    mode.value === "auto" ? systemDark.value : mode.value === "dark",
  );
  const { css } = useStyleTag("", { id: "yechuan-highlight" });
  watchEffect(() => {
    document.documentElement.classList.toggle("dark", dark.value);
    css.value = dark.value ? darkCode : lightCode;
  });
  return { mode, dark };
}
export function provideTheme(account: () => string) {
  const theme = createTheme(account);
  provide(themeKey, theme);
  return theme;
}
export function useTheme() {
  return inject(themeKey)!;
}
