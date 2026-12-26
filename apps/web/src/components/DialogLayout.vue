<script setup lang="ts">
import type { HTMLAttributes } from "vue";
import { cn } from "cn";
import { DialogContent } from "@/components/ui/dialog";
import { AlertDialogContent } from "@/components/ui/alert-dialog";
import { dialogSizes, type DialogSize } from "./dialogSizes";

defineOptions({ inheritAttrs: false });
const props = defineProps<{
  confirmation?: boolean;
  size?: DialogSize;
  class?: HTMLAttributes["class"];
}>();
</script>

<template>
  <!-- 只约束弹窗的可用空间。焦点、关闭动画和键盘事件仍由原组件处理。 -->
  <component
    :is="confirmation ? AlertDialogContent : DialogContent"
    :data-dialog-size="size ?? 'auto'"
    v-bind="$attrs"
    :class="
      cn(
        'flex max-h-[92dvh] w-[calc(100%-2rem)] min-w-0 flex-col overflow-hidden max-sm:p-4',
        '[@media(max-height:540px)]:max-h-[calc(100dvh-1rem)] [@media(max-height:540px)]:gap-2 [@media(max-height:540px)]:p-3',
        '[&_[data-slot=dialog-header]]:shrink-0 [&_[data-slot=dialog-footer]]:shrink-0',
        '[&_[data-slot=alert-dialog-header]]:shrink-0 [&_[data-slot=alert-dialog-footer]]:shrink-0',
        dialogSizes[size ?? 'auto'],
        props.class,
      )
    "
  >
    <slot />
  </component>
</template>
