<script
  setup
  lang="ts"
  generic="T extends { id: string; name: string; nickname?: string }"
>
import { watch } from "vue";
import { toast } from "@/lib/feedback";
import { get } from "@/api";
import { useServerPagination } from "@/composables/useServerPagination";
import {
  Table,
  TableHeader,
  TableRow,
  TableHead,
  TableBody,
  TableCell,
} from "@/components/ui/table";
import ListSearchForm from "./ListSearchForm.vue";
import ListPagination from "./ListPagination.vue";
import ListTableArea from "./ListTableArea.vue";

const props = defineProps<{
  path: string;
  revision?: number;
  busy: boolean;
  action: string;
}>();
const emit = defineEmits<{ unavailable: [value: boolean] }>();
defineSlots<{
  role(props: { row: T }): unknown;
  actions?(props: { row: T; disabled: boolean }): unknown;
}>();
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
  get,
  (msg) => toast.error(msg),
  () => props.revision ?? 0,
);
watch(unavailable, (value) => emit("unavailable", value), { immediate: true });
</script>
<template>
  <ListSearchForm
    v-model="keyword"
    placeholder="搜索账号或昵称"
    :disabled="busy || loading"
    @search="search"
    @reset="reset"
  />
  <ListTableArea
    :key="page + '/' + pageSize"
    :error="error"
    :loading="loading"
    :empty="!rows.length"
    @retry="load"
  >
    <Table
      ><TableHeader
        ><TableRow>
          <TableHead>账号</TableHead><TableHead>角色</TableHead
          ><TableHead v-if="action" data-table-fixed="right" class="w-32">{{
            action
          }}</TableHead>
        </TableRow></TableHeader
      >
      <TableBody
        ><TableRow v-for="item in rows" :key="item.id">
          <TableCell
            ><span class="block max-w-56 truncate" :title="item.name">{{
              item.name
            }}</span
            ><span
              v-if="item.nickname && item.nickname !== item.name"
              class="block max-w-56 truncate text-xs text-muted-foreground"
              :title="item.nickname"
              >{{ item.nickname }}</span
            ></TableCell
          >
          <TableCell><slot name="role" :row="item" /></TableCell>
          <TableCell v-if="action" data-table-fixed="right"
            ><slot name="actions" :row="item" :disabled="busy || unavailable"
          /></TableCell> </TableRow></TableBody
    ></Table>
  </ListTableArea>
  <ListPagination
    :refresh-error="refreshError"
    :loading="loading || busy"
    @retry="load"
    :total="
      !!error || (loading && !rows.length && !refreshError) ? null : total
    "
    :page="page"
    :page-count="pageCount"
    :page-size="pageSize"
    :disabled="busy || unavailable"
    @page="changePage"
    @size="changePageSize"
  />
</template>
