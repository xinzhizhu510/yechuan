<script setup lang="ts" generic="T extends { id: string }">
import { ref } from "vue";
import { ScrollArea } from "@/components/ui/scroll-area";
import { Table, TableBody, TableHeader, TableRow } from "@/components/ui/table";
import ListTableArea from "@/components/ListTableArea.vue";
import ListSearchForm from "@/components/ListSearchForm.vue";
import ListPagination from "@/components/ListPagination.vue";
import { useServerPagination } from "@/composables/useServerPagination";
import { message } from "@/api";
import { toast } from "@/lib/feedback";
import { spacesApi } from "./api";
const props = defineProps<{
  path: string;
  placeholder?: string;
  empty: string;
  disabled?: boolean;
  filters?: Record<string, string | null>;
  revision?: number;
}>();
const emit = defineEmits<{ reset: []; loaded: [rows: T[]] }>();
const query = ref("");
const {
  rows,
  total,
  page,
  pageCount,
  pageSize,
  keyword,
  loading,
  error,
  refreshError,
  unavailable,
  load,
  search,
  reset,
  changePage,
  changePageSize,
} = useServerPagination<T>(
  () => props.path,
  async (path, signal) => {
    const result = await spacesApi.page<T>(path + query.value, signal);
    if (!signal.aborted) emit("loaded", result.items);
    return result;
  },
  toast.error,
  () => props.revision ?? 0,
  message,
);
function filter() {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(props.filters ?? {}))
    if (value?.trim()) params.set(key, value.trim());
  query.value = params.size ? "&" + params : "";
  void search();
}
function clear() {
  query.value = "";
  emit("reset");
  void reset();
}
defineExpose({ load });
</script>
<template>
  <!-- 窄屏多行筛选仅在高度不足时局部滚动，表格和分页保留各自的空间。 -->
  <ScrollArea
    v-if="$slots.actions || placeholder"
    viewport-label="列表操作与筛选"
    class="-m-1 min-w-0 shrink-0 overflow-hidden [&>[data-slot=scroll-area-viewport]]:h-auto [&>[data-slot=scroll-area-viewport]]:max-h-[36dvh] [&>[data-slot=scroll-area-viewport]]:overscroll-contain"
  >
    <div class="flex min-w-0 flex-col gap-3 p-1">
      <div
        v-if="$slots.actions"
        class="flex shrink-0 flex-wrap items-center gap-2"
      >
        <slot
          name="actions"
          :blocked="unavailable || !!disabled"
          :refresh="load"
        />
      </div>
      <ListSearchForm
        v-if="placeholder"
        v-model="keyword"
        :placeholder="placeholder"
        :disabled="loading || disabled"
        @search="filter"
        @reset="clear"
        ><slot name="filters"
      /></ListSearchForm>
    </div>
  </ScrollArea>
  <ListTableArea
    :error="error"
    :loading="loading"
    :empty="!rows.length"
    :empty-text="empty"
    @retry="load"
  >
    <Table>
      <TableHeader
        ><TableRow><slot name="header" /></TableRow
      ></TableHeader>
      <TableBody
        ><TableRow v-for="row in rows" :key="row.id"
          ><slot :row="row" :blocked="unavailable || !!disabled" /></TableRow
      ></TableBody>
    </Table>
  </ListTableArea>
  <ListPagination
    :page="page"
    :page-count="pageCount"
    :page-size="pageSize"
    :total="
      !!error || (loading && !rows.length && !refreshError) ? null : total
    "
    :loading="loading"
    :disabled="loading || !!disabled"
    :refresh-error="refreshError"
    @page="changePage"
    @size="changePageSize"
    @retry="load"
  />
</template>
