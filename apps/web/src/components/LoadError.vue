<script setup lang="ts">
import { RefreshCw } from "@lucide/vue";
import { Button } from "@/components/ui/button";
import { Empty, EmptyDescription, EmptyTitle } from "@/components/ui/empty";
defineProps<{ error: string; loading?: boolean; title?: string }>();
defineEmits<{ retry: [] }>();
</script>
<template>
  <Empty role="status">
    <EmptyTitle>{{ title || "暂时无法加载数据" }}</EmptyTitle>
    <EmptyDescription>{{ error }}</EmptyDescription>
    <Button
      type="button"
      size="sm"
      variant="outline"
      :disabled="loading"
      @click="$emit('retry')"
      ><RefreshCw />重新加载</Button
    >
    <slot />
  </Empty>
</template>
