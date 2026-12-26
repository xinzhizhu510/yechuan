<script setup lang="ts">
import { ScrollArea } from "@/components/ui/scroll-area";
import { Empty, EmptyDescription } from "@/components/ui/empty";
import { Skeleton } from "@/components/ui/skeleton";
import LoadError from "./LoadError.vue";
defineProps<{
  error: string;
  loading: boolean;
  empty: boolean;
  emptyText?: string;
}>();
defineEmits<{ retry: [] }>();
</script>
<template>
  <!-- 让表头和右侧操作与同一 ScrollArea 视口同步。 -->
  <ScrollArea
    orientation="both"
    :aria-busy="loading"
    class="min-h-0 min-w-0 w-full flex-1 overflow-hidden [&>[data-slot=scroll-area-viewport]]:overscroll-contain [&_[data-slot=table-header]]:sticky [&_[data-slot=table-header]]:top-0 [&_[data-slot=table-header]]:z-10 [&_[data-slot=table-header]]:bg-background [&_[data-table-fixed=right]]:sticky [&_[data-table-fixed=right]]:right-0 [&_[data-table-fixed=right]]:z-1 [&_[data-table-fixed=right]]:bg-background [&_[data-table-fixed=right]]:text-center"
  >
    <LoadError
      v-if="error"
      :error="error"
      :loading="loading"
      @retry="$emit('retry')"
    />
    <div v-else-if="loading && empty" role="status">
      <span class="sr-only">正在加载列表…</span>
      <Skeleton class="h-12" />
    </div>
    <Empty v-else-if="empty" role="status"
      ><EmptyDescription>{{
        emptyText ?? "没有匹配的账号"
      }}</EmptyDescription></Empty
    >
    <slot v-else />
  </ScrollArea>
</template>
