<script setup lang="ts">
import type { HTMLAttributes } from "vue";
import { cn } from "cn";

const props = defineProps<{
  class?: HTMLAttributes["class"];
}>();
</script>

<template>
  <!-- 长表格由 ListTableArea 负责双轴滚动，弹窗中的独立表格只在外层开启横滚。 -->
  <div data-slot="table-container" class="relative w-full">
    <table
      data-slot="table"
      :class="cn('w-full caption-bottom text-sm', props.class)"
    >
      <slot />
    </table>
  </div>
</template>
