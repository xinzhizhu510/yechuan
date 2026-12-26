import type { InjectionKey } from "vue";
import type { Condition } from "./model";
export const openSearch: InjectionKey<() => void> = Symbol("openSearch");
export const openResults: InjectionKey<(query: Condition) => void> =
  Symbol("openResults");
