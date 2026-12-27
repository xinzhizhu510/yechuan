<script setup lang="ts">
import { ref, useTemplateRef } from "vue";
import { Button } from "@/components/ui/button";
import { TableCell, TableHead } from "@/components/ui/table";
import StatusBadge from "@/components/StatusBadge.vue";
import FormError from "@/components/FormError.vue";
import PageColumn from "@/components/PageColumn.vue";
import SpaceTable from "@/spaces/SpaceTable.vue";
import { useSubmit } from "@/team/team";
import { message, ApiError, writeResultUnknown } from "@/api";
import { toast } from "@/lib/feedback";
import { dateText } from "./routing";
import { permissions, type Grant, type Level } from "./types";
import { connectors } from "./api";
import Prompt from "./Prompt.vue";
const props = defineProps<{ level: Level }>();
const revision = ref(0);
const prompt = useTemplateRef("prompt");
const review = ref("");
const { busy, submit } = useSubmit((e) => {
  if (writeResultUnknown(e))
    review.value = "撤销结果待核对。请重新读取连接列表，确认授权是否仍然有效。";
  else if (e instanceof ApiError && e.status === 409) review.value = message(e);
  else toast.error(message(e));
});
const states: Record<string, string> = {
  active: "可用",
  paused: "已停用",
  expired: "已过期",
  pending: "待验证",
  revoked: "已撤销",
};
async function revoke(g: Grant) {
  const team = props.level === "team";
  const verb = team ? "收回团队授权" : "撤销连接";
  const detail = team
    ? "移除该连接在本团队的全部授权，不影响个人空间和其他团队的使用。"
    : "此连接将永久失效，设备对所有空间的访问都会中断。";
  if (
    (await prompt.value?.ask(
      verb + "？",
      g.user +
        " · " +
        g.name +
        "\n" +
        detail +
        "该连接未完成的请求将失效，已保存的文章保留。",
      verb,
      true,
    )) !== "yes"
  )
    return;
  void submit(async (signal) => {
    await connectors.changePolicy(
      props.level,
      { action: "revoke", id: g.id, version: g.version },
      signal,
    );
    if (signal.aborted) return;
    toast.success(team ? "已收回团队授权" : "已撤销连接");
    revision.value++;
  });
}
</script>
<template>
  <PageColumn size="wide" class="flex min-h-0 min-w-0 flex-1 flex-col gap-3">
    <div v-if="review" class="flex items-center gap-2">
      <div class="min-w-0 flex-1">
        <FormError kind="review" :message="review" />
      </div>
      <Button
        size="sm"
        variant="outline"
        @click="
          review = '';
          revision++;
        "
        >重新加载</Button
      >
    </div>
    <!-- @vue-generic {Grant} -->
    <SpaceTable
      :path="'/connectors/' + level + '/grants'"
      :revision="revision"
      placeholder="搜索连接名称或账号"
      empty="没有匹配的授权连接"
      :disabled="busy || !!review"
    >
      <template #header
        ><TableHead>连接名称</TableHead><TableHead>账号</TableHead
        ><TableHead>申请的操作</TableHead><TableHead>最近调用</TableHead
        ><TableHead>状态</TableHead
        ><TableHead data-table-fixed="right">操作</TableHead></template
      >
      <template #default="{ row, blocked }">
        <TableCell class="max-w-56 wrap-anywhere whitespace-normal">{{
          row.name
        }}</TableCell>
        <TableCell>{{ row.user }}</TableCell>
        <TableCell class="max-w-80 wrap-anywhere whitespace-normal">{{
          row.permissions.map((p) => permissions[p]).join("、")
        }}</TableCell>
        <TableCell>{{ dateText(row.lastUsedAt) }}</TableCell>
        <TableCell
          ><StatusBadge
            :tone="
              row.status === 'active'
                ? 'success'
                : row.status === 'pending'
                  ? 'info'
                  : row.status === 'expired'
                    ? 'warning'
                    : 'neutral'
            "
            >{{ states[row.status] || "不可用" }}</StatusBadge
          ></TableCell
        >
        <TableCell data-table-fixed="right"
          ><Button
            size="sm"
            variant="outline"
            :disabled="blocked || row.status === 'revoked'"
            @click="revoke(row)"
            >{{ level === "team" ? "收回授权" : "撤销连接" }}</Button
          ></TableCell
        >
      </template>
    </SpaceTable></PageColumn
  >
  <Prompt ref="prompt" />
</template>
