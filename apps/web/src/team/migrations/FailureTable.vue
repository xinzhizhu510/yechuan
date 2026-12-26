<script setup lang="ts">
import ListPagination from "@/components/ListPagination.vue";
import ListTableArea from "@/components/ListTableArea.vue";
import {
  Table,
  TableBody,
  TableCaption,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { bytes, type Failure, type Pagination } from "./model";

const props = defineProps<{ list: Pagination<Failure>; disabled: boolean }>();
const {
  rows,
  total,
  page,
  pageCount,
  pageSize,
  loading,
  error,
  refreshError,
  unavailable,
  load,
  changePage,
  changePageSize,
} = props.list;
</script>

<template>
  <section
    aria-label="迁移失败项"
    class="flex min-h-0 min-w-0 flex-1 flex-col gap-2"
  >
    <ListTableArea
      :key="page + '/' + pageSize"
      :error="error"
      :loading="loading"
      :empty="!rows.length"
      empty-text="当前没有迁移失败的文件"
      @retry="load"
    >
      <Table>
        <TableCaption class="sr-only">迁移失败的文件及原因</TableCaption>
        <TableHeader>
          <TableRow>
            <TableHead scope="col">文件类别</TableHead>
            <TableHead scope="col">失败原因</TableHead>
            <TableHead scope="col">文件大小</TableHead>
            <TableHead scope="col">记录 ID</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow v-for="item in rows" :key="item.kind + '/' + item.recordId">
            <TableCell>{{
              item.kind === "assets" ? "图片或附件" : "导入原件"
            }}</TableCell>
            <TableCell class="min-w-48 whitespace-normal wrap-anywhere">
              <p>{{ item.message }}</p>
              <code class="text-xs text-muted-foreground"
                ><span class="sr-only">错误码 </span>{{ item.code }}</code
              >
            </TableCell>
            <TableCell class="tabular-nums" :title="item.sizeBytes + ' 字节'">{{
              bytes(item.sizeBytes)
            }}</TableCell>
            <TableCell>
              <div class="text-xs text-muted-foreground">
                {{ item.kind === "assets" ? "附件 ID" : "文集 ID" }}
              </div>
              <code class="select-all text-xs">{{ item.recordId }}</code>
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </ListTableArea>
    <ListPagination
      :refresh-error="refreshError"
      :loading="loading || disabled"
      :total="
        !!error || (loading && !rows.length && !refreshError) ? null : total
      "
      :page="page"
      :page-count="pageCount"
      :page-size="pageSize"
      :disabled="disabled || unavailable"
      @retry="load"
      @page="changePage"
      @size="changePageSize"
    />
  </section>
</template>
