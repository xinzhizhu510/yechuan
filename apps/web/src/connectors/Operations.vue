<script setup lang="ts">
import { computed, ref, watch } from "vue";
import {
  useServerPagination,
  type Page,
} from "@/composables/useServerPagination";
import { get, message } from "@/api";
import { toast } from "@/lib/feedback";
import { go, spaceURL } from "@/spaces/context";
import { date } from "@/spaces/api";
import {
  Table,
  TableHeader,
  TableBody,
  TableRow,
  TableHead,
  TableCell,
} from "@/components/ui/table";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@/components/ui/sheet";
import { Button } from "@/components/ui/button";
import { SelectItem } from "@/components/ui/select";
import { ScrollArea } from "@/components/ui/scroll-area";
import PageColumn from "@/components/PageColumn.vue";
import ListSearchForm from "@/components/ListSearchForm.vue";
import ListTableArea from "@/components/ListTableArea.vue";
import ListPagination from "@/components/ListPagination.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import DateRangeField from "@/components/DateRangeField.vue";
import OptionSelect from "@/components/OptionSelect.vue";
import type { Level, EventRow } from "./types";
const props = withDefaults(
  defineProps<{ level?: Level | "mine"; pending?: boolean }>(),
  { level: "mine" },
);
const emit = defineEmits<{ count: [n: number] }>();
const tools: Record<string, string> = {
  get_context: "验证连接",
  list_books: "查询文集",
  list_tree: "查询目录",
  list_templates: "查看模板",
  search: "搜索",
  find_similar: "查重",
  get_document: "读取文章",
  get_history: "查看历史",
  save_record: "创建草稿",
  append_document: "追加内容",
  prepare_update: "修改草稿",
  prepare_publish: "申请发布",
  create_folder: "创建目录",
  upload_asset: "暂存文件",
  get_operation: "核对结果",
};
const states: Record<string, string> = {
  needs_confirmation: "待确认",
  needs_choice: "待选择",
  ok: "成功",
  saved: "已保存",
  published: "已发布",
  submitted: "已送审",
  expired: "已失效",
  failed: "失败",
  staged: "已暂存",
  rejected: "已拒绝",
};
const from = ref<string | null>(null),
  to = ref<string | null>(null),
  state = ref<string | null>(null),
  tool = ref<string | null>(null),
  applied = ref("");
const detail = ref<EventRow>();
const source = computed(() => "/connectors/" + props.level + "/events");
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
} = useServerPagination<EventRow>(
  () => source.value,
  async (path, signal) => {
    const response = await get<Page<EventRow>>(
      path + (props.pending ? "&pending=true" : applied.value),
      signal,
    );
    if (!signal.aborted) emit("count", response.total);
    return response;
  },
  toast.error,
  undefined,
  message,
);
watch(rows, () => {
  detail.value = undefined;
});
function filter() {
  const params = new URLSearchParams();
  if (tool.value) params.set("tool", tool.value);
  if (state.value) params.set("state", state.value);
  if (from.value)
    params.set("from", new Date(from.value + "T00:00:00").toISOString());
  if (to.value) {
    const end = new Date(to.value + "T00:00:00");
    end.setDate(end.getDate() + 1);
    params.set("to", end.toISOString());
  }
  applied.value = "&" + params;
  void search();
}
function clear() {
  from.value = to.value = tool.value = state.value = null;
  applied.value = "";
  void reset();
}
function inspect(row: EventRow) {
  if (props.level === "mine" && row.state === "needs_confirmation")
    go("#account/review/" + row.id);
  else detail.value = row;
}
</script>
<template>
  <PageColumn size="wide" class="flex min-h-0 flex-1 flex-col gap-3">
    <div v-if="pending" class="flex items-center justify-between gap-2">
      <p class="text-sm text-muted-foreground">
        核对助手请求。文集审核仍按原流程处理。
      </p>
      <Button variant="outline" size="sm" :disabled="loading" @click="load()"
        >刷新</Button
      >
    </div>
    <ScrollArea
      v-else
      viewport-label="查询调用记录"
      class="shrink-0 [&>[data-slot=scroll-area-viewport]]:max-h-[36dvh]"
    >
      <ListSearchForm
        v-model="keyword"
        placeholder="搜索连接或账号"
        :disabled="loading"
        @search="filter"
        @reset="clear"
      >
        <DateRangeField
          class="order-first"
          v-model:from="from"
          v-model:to="to"
        />
        <OptionSelect
          v-model="tool"
          clearable
          placeholder="全部操作"
          aria-label="操作类型"
          class="w-full"
          ><SelectItem v-for="(label, k) in tools" :value="k" :key="k">{{
            label
          }}</SelectItem></OptionSelect
        >
        <OptionSelect
          v-model="state"
          clearable
          placeholder="全部结果"
          aria-label="操作结果"
          class="w-full"
          ><SelectItem v-for="(label, k) in states" :value="k" :key="k">{{
            label
          }}</SelectItem></OptionSelect
        >
      </ListSearchForm></ScrollArea
    >
    <ListTableArea
      :loading="loading"
      :error="error"
      :empty="!rows.length"
      :empty-text="pending ? '暂无待确认请求' : '没有匹配的调用记录'"
      @retry="load"
    >
      <Table
        ><TableHeader
          ><TableRow
            ><TableHead>{{ pending ? "到期时间" : "调用时间" }}</TableHead
            ><TableHead>连接</TableHead
            ><TableHead v-if="level === 'mine'">文集 / 文档</TableHead
            ><TableHead v-if="level !== 'mine'">账号</TableHead
            ><TableHead>操作</TableHead><TableHead>结果</TableHead
            ><TableHead>{{ pending ? "版本" : "耗时" }}</TableHead
            ><TableHead class="sticky right-0 w-24 bg-background text-center"
              >操作</TableHead
            ></TableRow
          ></TableHeader
        >
        <TableBody
          ><TableRow v-for="e in rows" :key="e.id">
            <TableCell>{{
              date(pending ? e.expiresAt : e.createdAt)
            }}</TableCell>
            <TableCell>{{ e.connection }}</TableCell><TableCell
              v-if="level === 'mine'"
              class="max-w-56 truncate"
              :title="e.target"
              >{{ e.target || (e.nodeId ? "不可访问" : "—") }}</TableCell
            ><TableCell v-if="level !== 'mine'">{{ e.user }}</TableCell>
            <TableCell>{{
              e.action === "submit" ? "提交审核" : tools[e.tool]
            }}</TableCell>
            <TableCell
              ><StatusBadge
                :tone="
                  e.state === 'failed'
                    ? 'danger'
                    : e.state === 'needs_confirmation'
                      ? 'warning'
                      : ['expired', 'rejected'].includes(e.state)
                        ? 'neutral'
                        : e.state === 'needs_choice'
                          ? 'info'
                          : 'success'
                "
                >{{ states[e.state] || e.state }}</StatusBadge
              ></TableCell
            >
            <TableCell>{{
              pending ? "V" + e.version : e.elapsed + " ms"
            }}</TableCell>
            <TableCell class="sticky right-0 bg-background text-center"
              ><Button
                size="sm"
                variant="outline"
                :disabled="unavailable"
                @click="inspect(e)"
                >{{
                  level === "mine" && e.state === "needs_confirmation"
                    ? "核对"
                    : "详情"
                }}</Button
              ></TableCell
            >
          </TableRow></TableBody
        ></Table
      >
    </ListTableArea>
    <ListPagination
      :page="page"
      :page-count="pageCount"
      :page-size="pageSize"
      :total="error || (loading && !rows.length) ? null : total"
      :loading="loading"
      :disabled="loading"
      :refresh-error="refreshError"
      @page="changePage"
      @size="changePageSize"
      @retry="load"
    />
  </PageColumn>
  <Sheet :open="!!detail" @update:open="!$event && (detail = undefined)">
    <SheetContent
      ><SheetHeader
        ><SheetTitle>调用详情</SheetTitle
        ><SheetDescription
          >{{ detail?.connection }} · {{ detail?.user }}</SheetDescription
        ></SheetHeader
      >
      <ScrollArea v-if="detail" class="min-h-0 flex-1 px-4"
        ><div class="grid gap-3 text-sm wrap-anywhere">
          <p>{{ tools[detail.tool] }} · {{ states[detail.state] }}</p>
          <p>{{ date(detail.createdAt) }} · {{ detail.elapsed }} ms</p>
          <p v-if="detail.version">文档版本 V{{ detail.version }}</p>
          <p>
            已脱敏 {{ detail.redactions }} 处 · 附件 {{ detail.attachments }} 个
          </p>
          <p v-if="detail.code">错误码 {{ detail.code }}</p>
          <p>操作编号 {{ detail.id }}</p>
          <p>请求标识 {{ detail.requestId }}</p>
          <Button
            v-if="level === 'mine' && detail.nodeId && detail.target"
            variant="outline"
            as-child
            ><a
              :href="
                spaceURL(
                  detail.spaceId,
                  '#book/' + detail.bookId + '/' + detail.nodeId,
                ).href
              "
              >打开文档</a
            ></Button
          >
        </div></ScrollArea
      >
    </SheetContent></Sheet
  >
</template>
