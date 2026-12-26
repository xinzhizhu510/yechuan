<script setup lang="ts">
import { computed, shallowRef } from "vue";
import { ApiError, message } from "@/api";
import { toast } from "@/lib/feedback";
import { useServerPagination } from "@/composables/useServerPagination";
import { date } from "@/spaces/api";
import { useSpaces } from "@/spaces/context";
import ListPagination from "@/components/ListPagination.vue";
import ListTableArea from "@/components/ListTableArea.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { ScrollArea } from "@/components/ui/scroll-area";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableHeader,
  TableHead,
  TableBody,
  TableRow,
  TableCell,
} from "@/components/ui/table";
import { actionNames } from "../types";
import {
  aiAdmin,
  type UsageScope,
  type UsageItem,
  type UsageTotals,
} from "./api";

const props = defineProps<{ scope: UsageScope }>();
const { current: space, user, refresh } = useSpaces();
const stats = shallowRef<UsageTotals>();
const actions: Record<string, string> = { ...actionNames, test: "连接测试" };
const statuses: Record<string, string> = {
  success: "成功",
  running: "处理中",
  expired: "已超时",
  ai_cancelled: "已取消",
  ai_auth_failed: "模型鉴权失败",
  ai_rate_limited: "服务限流",
  ai_timeout: "连接超时",
  ai_service_error: "模型服务异常",
  ai_unavailable: "服务不可用",
  ai_incomplete: "输出不完整",
  ai_invalid_output: "结果校验失败",
  invalid_ai_response: "响应格式错误",
  ai_response_too_large: "结果过长",
};
const {
  rows,
  total,
  page,
  pageCount,
  pageSize,
  loading,
  error,
  refreshError,
  load,
  changePage,
  changePageSize,
} = useServerPagination<UsageItem>(
  () => aiAdmin.usagePath,
  async (path, signal) => {
    try {
      const result = await aiAdmin.usage(path, props.scope, signal);
      if (!signal.aborted) {
        const { today, month, unknown, inputTokens, outputTokens } = result;
        stats.value = { today, month, unknown, inputTokens, outputTokens };
      }
      return result;
    } catch (reason) {
      if (
        !signal.aborted &&
        reason instanceof ApiError &&
        [403, 404].includes(reason.status)
      ) {
        stats.value = undefined;
        void refresh().catch(() =>
          toast.error("暂时无法刷新空间，请重新加载。"),
        );
      }
      throw reason;
    }
  },
  toast.error,
  undefined,
  message,
);
const statsText = computed(() => {
  const s = stats.value;
  if (!s || error.value) return "";
  return (
    "今日 " +
    s.today.toLocaleString() +
    " 次 · 本月 " +
    s.month.toLocaleString() +
    " 次（UTC）"
  );
});
const count = (n: number | null) => (n === null ? "未知" : n.toLocaleString());
defineExpose({ load, loading });
</script>
<template>
  <ScrollArea
    orientation="horizontal"
    class="min-w-0 shrink-0"
    viewport-label="调用统计"
  >
    <div
      class="grid h-14 content-start gap-1 text-sm whitespace-nowrap tabular-nums"
    >
      <template v-if="stats && !error">
        <span>{{ statsText }}</span>
        <p class="text-muted-foreground">
          已知用量合计 · 输入 {{ count(stats.inputTokens) }} Token · 输出
          {{ count(stats.outputTokens) }} Token · 用量未知
          {{ count(stats.unknown) }} 条
        </p>
      </template>
      <template v-else-if="loading">
        <Skeleton class="h-5 w-40" />
        <Skeleton class="h-5 w-64" />
      </template>
    </div>
  </ScrollArea>
  <ListTableArea
    :loading="loading"
    :error="error"
    :empty="!rows.length"
    empty-text="暂无调用记录"
    @retry="load"
  >
    <Table>
      <TableHeader
        ><TableRow>
          <TableHead>调用时间</TableHead>
          <TableHead>操作</TableHead>
          <TableHead>模型</TableHead>
          <TableHead>状态</TableHead>
          <TableHead>耗时</TableHead>
          <TableHead>输入 Token</TableHead>
          <TableHead>输出 Token</TableHead>
          <TableHead v-if="scope !== 'mine'">账号 ID</TableHead>
          <TableHead v-if="scope === 'platform'">空间 ID</TableHead>
          <TableHead>请求编号</TableHead>
        </TableRow></TableHeader
      >
      <TableBody>
        <TableRow v-for="item in rows" :key="item.id">
          <TableCell>{{ date(item.startedAt) }}</TableCell>
          <TableCell>{{ actions[item.action] ?? item.action }}</TableCell>
          <TableCell
            ><span class="block max-w-48 truncate" :title="item.model">{{
              item.model
            }}</span></TableCell
          >
          <TableCell>
            <StatusBadge
              :tone="
                item.status === 'success'
                  ? 'success'
                  : item.status === 'running'
                    ? 'info'
                    : item.status === 'ai_cancelled'
                      ? 'neutral'
                      : 'danger'
              "
              :title="item.status"
              >{{
                statuses[item.status] ?? "失败 · " + item.status
              }}</StatusBadge
            >
          </TableCell>
          <TableCell>{{
            item.durationMs == null ? "—" : count(item.durationMs) + " ms"
          }}</TableCell>
          <TableCell>{{ count(item.inputTokens) }}</TableCell>
          <TableCell>{{ count(item.outputTokens) }}</TableCell>
          <TableCell v-if="scope !== 'mine'">{{
            item.userId === user.id ? "我" : item.userId
          }}</TableCell>
          <TableCell v-if="scope === 'platform'">{{
            item.spaceId === space.id ? space.name : item.spaceId
          }}</TableCell>
          <TableCell>{{ item.requestId || "—" }}</TableCell>
        </TableRow>
      </TableBody>
    </Table>
  </ListTableArea>
  <ListPagination
    :total="
      !!error || (loading && !rows.length && !refreshError) ? null : total
    "
    :page="page"
    :page-count="pageCount"
    :page-size="pageSize"
    :disabled="loading || !!error"
    :loading="loading"
    :refresh-error="refreshError"
    @retry="load"
    @page="changePage"
    @size="changePageSize"
  />
</template>
