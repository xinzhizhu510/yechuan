<script setup lang="ts">
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "cn";
import type { HTMLAttributes } from "vue";
// defineAsyncComponent 会向占位组件转交原页面的所有参数，不透传到 DOM。
defineOptions({ inheritAttrs: false });
const props = defineProps<{
  label?: string;
  class?: HTMLAttributes["class"];
}>();
</script>

<template>
  <div
    role="status"
    :class="
      cn(
        'mx-auto grid w-full min-w-0 max-w-2xl content-start gap-4 p-4',
        props.class,
      )
    "
  >
    <span class="sr-only">{{ label ?? "正在加载页面…" }}</span>
    <Skeleton class="h-6 w-2/5" />
    <Skeleton class="h-4 w-full" />
    <Skeleton class="h-4 w-4/5" />
  </div>
</template>
