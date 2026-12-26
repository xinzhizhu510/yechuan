<script setup lang="ts">
import { computed } from "vue";
import { useWorkspacePreferences } from "@/composables/useWorkspacePreferences";
import { Separator } from "@/components/ui/separator";

const props = defineProps<{
  open: boolean;
  comparison?: boolean;
  preview?: boolean;
  fullWidth?: boolean;
}>();
const { outlineWidth } = useWorkspacePreferences();
// 相对双栏容器计算，保留搜索结果与预览原有的 1:1.25 比例。
// 内容层与外框分别定宽，收起时避免每帧重排正文。
const width = computed(() => {
  if (props.fullWidth) return "w-full";
  if (props.comparison) return "w-[50cqi]";
  if (props.preview) return "w-[55.556cqi]";
  return outlineWidth.value;
});
</script>

<template>
  <!-- 保持同一份评论输入和滚动容器，收起时立即移出键盘焦点顺序。 -->
  <div
    :inert="!open"
    :class="[
      open ? width : 'invisible w-0',
      !fullWidth &&
        'motion-safe:transition-[width,visibility] motion-safe:duration-(--motion-panel)',
    ]"
    class="flex min-h-0 min-w-0 shrink-0 overflow-clip ease-out"
  >
    <div :class="width" class="flex min-h-0 shrink-0 [transition:inherit]">
      <Separator v-if="!fullWidth" orientation="vertical" />
      <slot />
    </div>
  </div>
</template>
