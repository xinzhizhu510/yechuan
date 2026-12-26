import { computed, reactive, watch } from "vue";
import { newPosition, type Mode, type Position } from "./mode";

// 仅在当前工作区实例保存定位信息。关闭标签、文档被移除或权限变化时一起丢弃。
export function useTabPosition(
  current: () => string | undefined,
  tabs: () => { id: string }[],
  positions = new Map<string, Position>(),
) {
  const position = computed(() => {
    const id = current();
    if (!id) return newPosition();
    let value = positions.get(id);
    if (!value) {
      value = reactive(newPosition());
      positions.set(id, value);
    }
    return value;
  });
  watch(
    () => tabs().map((tab) => tab.id),
    (ids) => {
      const open = new Set(ids);
      for (const id of positions.keys()) {
        if (!open.has(id)) positions.delete(id);
      }
    },
  );
  const mode = computed<Mode>({
    get: () => position.value.mode,
    set: (value) => {
      if (value !== "preview") position.value.lastEdit = value;
      position.value.mode = value;
    },
  });
  return { position, mode };
}
