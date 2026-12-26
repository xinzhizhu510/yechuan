<script setup lang="ts">
import { ref, type HTMLAttributes } from "vue";
import { useTimeoutFn } from "@vueuse/core";
import { skeletonDelay } from "@/lib/motion";
import { cn } from "cn";

const props = defineProps<{ class?: HTMLAttributes["class"] }>();
// 立即占位，慢请求才显示骨架。离开页面时 VueUse 会清理计时器。
const visible = ref(false);
useTimeoutFn(() => {
  visible.value = true;
}, skeletonDelay);
</script>

<template>
  <div
    data-slot="skeleton"
    aria-hidden="true"
    :class="
      cn(
        'rounded-md bg-primary/10',
        visible ? 'motion-safe:animate-pulse' : 'invisible',
        props.class,
      )
    "
  />
</template>
