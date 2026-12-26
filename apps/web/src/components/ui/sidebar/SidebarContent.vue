<script setup lang="ts">
import type { HTMLAttributes } from "vue";
import { cn } from "cn";
import { ScrollArea } from "@/components/ui/scroll-area";

const props = defineProps<{
  class?: HTMLAttributes["class"];
}>();
</script>

<template>
  <ScrollArea
    data-slot="sidebar-content"
    data-sidebar="content"
    viewport-label="侧栏导航"
    :class="
      cn(
        'min-h-0 min-w-0 flex-1 overflow-hidden [&>[data-slot=scroll-area-viewport]]:overscroll-contain',
        '[&>[data-slot=scroll-area-viewport]>div]:flex [&>[data-slot=scroll-area-viewport]>div]:min-h-full [&>[data-slot=scroll-area-viewport]>div]:flex-col [&>[data-slot=scroll-area-viewport]>div]:gap-2',
        props.class,
      )
    "
  >
    <slot />
  </ScrollArea>
</template>
