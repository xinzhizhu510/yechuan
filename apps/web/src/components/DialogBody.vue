<script setup lang="ts">
import type { HTMLAttributes } from "vue";
import { ScrollArea } from "@/components/ui/scroll-area";

const props = defineProps<{ class?: HTMLAttributes["class"] }>();
</script>

<template>
  <!-- 短弹窗按内容收缩，固定尺寸弹窗的主内容区传入 flex-1 占据剩余空间。 -->
  <ScrollArea fit-content :class="props.class">
    <slot />
  </ScrollArea>
</template>
