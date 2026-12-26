<script setup lang="ts">
import type { HTMLAttributes } from "vue";
import { cn } from "cn";
import { ScrollArea } from "@/components/ui/scroll-area";

const props = defineProps<{
  as?: "div" | "main";
  class?: HTMLAttributes["class"];
}>();
</script>
<template>
  <!-- 独立页面空间不足时允许整页滚动，避免 body 和内部表单同时出现滚动条。 -->
  <ScrollArea class="h-dvh overflow-hidden" :viewport-tabindex="-1">
    <component
      :is="as ?? 'div'"
      :class="
        cn(
          'min-h-dvh min-w-0',
          as === 'main' ? 'grid place-content-center' : 'flex flex-col',
          props.class,
        )
      "
    >
      <slot />
    </component>
  </ScrollArea>
</template>
