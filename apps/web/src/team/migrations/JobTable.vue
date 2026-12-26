<script setup lang="ts">
import { computed, nextTick, ref, useId, watch } from "vue";
import { ChevronRight } from "@lucide/vue";
import IconButton from "@/components/IconButton.vue";
import ListPagination from "@/components/ListPagination.vue";
import ListTableArea from "@/components/ListTableArea.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import {
  Table,
  TableBody,
  TableCaption,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import {
  direction,
  statusLabel,
  statusTone,
  timestamp,
  type Job,
  type Pagination,
} from "./model";

const props = defineProps<{
  list: Pagination<Job>;
  disabled: boolean;
  live?: Job;
}>();
const emit = defineEmits<{ detail: [id: string] }>();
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
const jobs = computed(() => {
  // 轮询只更新当前页已有的任务，新增任务的位置和总数由服务端分页决定。
  const live = props.live;
  return live
    ? rows.value.map((job) => (job.id === live.id ? live : job))
    : rows.value;
});
const blocked = computed(() => props.disabled || unavailable.value);
const root = ref<HTMLElement>();
const prefix = useId();
let previous: { id: string; top: number; left: number } | undefined;
function viewport() {
  return root.value?.querySelector<HTMLElement>(
    '[data-slot="scroll-area-viewport"]',
  );
}
function detail(id: string) {
  if (blocked.value) return;
  const area = viewport();
  previous = { id, top: area?.scrollTop ?? 0, left: area?.scrollLeft ?? 0 };
  emit("detail", id);
}
function focusRow() {
  if (!previous) return;
  const button = document.getElementById(prefix + previous.id);
  if (button && !blocked.value) button.focus({ preventScroll: true });
  else root.value?.focus({ preventScroll: true });
  if (!blocked.value) previous = undefined;
}
async function restoreFocus() {
  await nextTick();
  if (!previous) return;
  const area = viewport();
  if (area) {
    area.scrollTop = previous.top;
    area.scrollLeft = previous.left;
  }
  focusRow();
}
// 返回时可能还在刷新。只在焦点仍留在列表容器时恢复，避免抢走用户已移动的焦点。
watch(
  blocked,
  (value) => {
    if (!value && document.activeElement === root.value) focusRow();
  },
  { flush: "post" },
);
defineExpose({ restoreFocus });
</script>

<template>
  <section
    ref="root"
    tabindex="-1"
    aria-label="文件迁移任务"
    class="flex min-h-0 min-w-0 flex-1 flex-col gap-2"
  >
    <ListTableArea
      :key="page + '/' + pageSize"
      :error="error"
      :loading="loading"
      :empty="!jobs.length"
      empty-text="还没有文件迁移任务"
      @retry="load"
    >
      <Table>
        <TableCaption class="sr-only"
          >文件迁移任务，按创建时间从新到旧排列</TableCaption
        >
        <TableHeader>
          <TableRow>
            <TableHead scope="col">迁移方向</TableHead>
            <TableHead scope="col">状态</TableHead>
            <TableHead scope="col">已处理 / 总文件数</TableHead>
            <TableHead scope="col">创建时间</TableHead>
            <TableHead scope="col">重试来源</TableHead>
            <TableHead
              scope="col"
              data-table-fixed="right"
              class="w-24 min-w-24"
              >操作</TableHead
            >
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow v-for="job in jobs" :key="job.id">
            <TableCell>
              <div>{{ direction(job) }}</div>
              <span class="sr-only">任务 ID </span>
              <code
                class="block max-w-[10ch] truncate text-xs text-muted-foreground select-all"
                :title="job.id"
                >{{ job.id }}</code
              >
            </TableCell>
            <TableCell>
              <StatusBadge :tone="statusTone[job.status]">{{
                statusLabel[job.status]
              }}</StatusBadge>
            </TableCell>
            <TableCell class="tabular-nums">
              <div v-if="job.totalFiles">
                {{ job.succeeded + job.failed }} / {{ job.totalFiles }}
              </div>
              <div v-else>0</div>
              <div
                v-if="job.failed || job.remaining"
                class="text-xs text-muted-foreground"
              >
                失败 {{ job.failed }} · 未处理 {{ job.remaining }}
              </div>
            </TableCell>
            <TableCell
              ><time :datetime="job.createdAt">{{
                timestamp(job.createdAt)
              }}</time></TableCell
            >
            <TableCell>
              <code
                v-if="job.retryOf"
                class="block max-w-[10ch] truncate text-xs select-all"
                :title="job.retryOf"
                >{{ job.retryOf }}</code
              >
              <span v-else class="text-muted-foreground">无</span>
            </TableCell>
            <TableCell data-table-fixed="right">
              <IconButton
                :id="prefix + job.id"
                label="查看详情"
                :aria-label="'查看迁移任务 ' + job.id + ' 的详情'"
                :disabled="blocked"
                @click="detail(job.id)"
                ><ChevronRight
              /></IconButton>
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </ListTableArea>
    <ListPagination
      :refresh-error="refreshError"
      :loading="loading || disabled"
      :total="
        !!error || (loading && !jobs.length && !refreshError) ? null : total
      "
      :page="page"
      :page-count="pageCount"
      :page-size="pageSize"
      :disabled="blocked"
      @retry="load"
      @page="changePage"
      @size="changePageSize"
    />
  </section>
</template>
