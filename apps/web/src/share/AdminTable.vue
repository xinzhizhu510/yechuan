<script setup lang="ts" generic="T extends Share | Visit">
import { watch } from "vue";
import { toast } from "@/lib/feedback";
import { ApiError } from "@/api";
import { useRefresh } from "@/composables/useRefresh";
import { useServerPagination } from "@/composables/useServerPagination";
import { Table, TableHeader, TableRow, TableBody } from "@/components/ui/table";
import ListTableArea from "@/components/ListTableArea.vue";
import ListPagination from "@/components/ListPagination.vue";
import { shareApi, type Share, type Visit } from "./adminApi";

const props = defineProps<{
  path: string;
  revision: number;
  emptyText: string;
  blocked: boolean;
}>();
const emit = defineEmits<{
  denied: [];
  loaded: [items: T[]];
  failed: [value: boolean];
}>();
defineSlots<{
  header(): unknown;
  row(props: { item: T; disabled: boolean }): unknown;
}>();

const {
  rows,
  page,
  pageSize,
  total,
  pageCount,
  loading,
  error,
  refreshError,
  unavailable,
  load,
  changePage,
  changePageSize,
} = useServerPagination<T>(
  () => props.path,
  async (url, signal) => {
    try {
      const result = await shareApi.page<T>(url, signal);
      if (!signal.aborted) emit("loaded", result.items);
      return result;
    } catch (e) {
      if (
        !signal.aborted &&
        e instanceof ApiError &&
        [401, 403, 404].includes(e.status)
      )
        emit("denied");
      throw e;
    }
  },
  (msg) => toast.error(msg),
  () => props.revision,
);
watch([error, refreshError], () =>
  emit("failed", !!error.value || refreshError.value),
);
useRefresh(async () => {
  if (props.blocked || loading.value) return;
  await load();
  return !unavailable.value;
}, 30000);
</script>
<template>
  <div
    class="flex min-h-0 min-w-0 flex-1 flex-col gap-3 [@media(max-height:540px)]:gap-2"
  >
    <ListTableArea
      :key="page + '/' + pageSize"
      :error="error"
      :loading="loading"
      :empty="!rows.length"
      :empty-text="emptyText"
      @retry="load"
    >
      <Table>
        <TableHeader
          ><TableRow><slot name="header" /></TableRow
        ></TableHeader>
        <TableBody
          ><TableRow v-for="(item, i) in rows" :key="'id' in item ? item.id : i"
            ><slot
              name="row"
              :item="item"
              :disabled="blocked || unavailable" /></TableRow
        ></TableBody>
      </Table>
    </ListTableArea>
    <ListPagination
      :refresh-error="refreshError"
      :loading="loading || blocked"
      @retry="load"
      :total="
        !!error || (loading && !rows.length && !refreshError) ? null : total
      "
      :page="page"
      :page-size="pageSize"
      :page-count="pageCount"
      :disabled="blocked || unavailable"
      @page="changePage"
      @size="changePageSize"
    />
  </div>
</template>
