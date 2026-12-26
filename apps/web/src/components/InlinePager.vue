<script setup lang="ts">
import { Button } from "@/components/ui/button";

defineProps<{
  page: number;
  pageCount: number;
  disabled?: boolean;
  loading?: boolean;
}>();
defineEmits<{ page: [value: number] }>();
</script>

<template>
  <!-- 小型选人表单没有独立表格。换页时保留两个按钮，清空尚未确认的总页数。 -->
  <div class="flex shrink-0 items-center gap-1 text-sm">
    <Button
      type="button"
      variant="outline"
      size="sm"
      :disabled="loading || disabled || page <= 1"
      @click="$emit('page', page - 1)"
      >上一页</Button
    >
    <span class="w-20 truncate text-center tabular-nums" role="status">
      {{ loading ? "加载中…" : page + " / " + pageCount }}
    </span>
    <Button
      type="button"
      variant="outline"
      size="sm"
      :disabled="loading || disabled || page >= pageCount"
      @click="$emit('page', page + 1)"
      >下一页</Button
    >
  </div>
</template>
