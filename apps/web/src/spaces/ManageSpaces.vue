<script setup lang="ts">
import { computed, ref, shallowRef } from "vue";
import { Ellipsis } from "@lucide/vue";
import { TableHead, TableCell } from "@/components/ui/table";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import {
  Field,
  FieldLabel,
  FieldDescription,
  FieldError,
} from "@/components/ui/field";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { toast } from "@/lib/feedback";
import { useSpaceAction } from "./useSpaceAction";
import StatusBadge from "@/components/StatusBadge.vue";
import SpaceTable from "./SpaceTable.vue";
import ActionDialog from "./ActionDialog.vue";
import { spacesApi, date, size, statusNames, type Managed } from "./api";
import { useSpaces } from "./context";
const { refresh } = useSpaces();
const actions = {
  suspend: "停用团队",
  resume: "启用团队",
  restore: "批准恢复",
  quota: "设置存储额度",
  replaceOwner: "更换所有者",
};
const notes = {
  suspend: "将阻断团队访问、邀请与分享，数据仍会保留。重新启用不会恢复旧链接。",
  resume: "恢复成员访问。原有邀请和分享链接不会自动恢复。",
  restore: "恢复该团队及其数据。继续前请核验团队成员和分享策略。",
  quota: "容量按团队内的逻辑用量统计。设为 0 表示不限制。",
  replaceOwner:
    "原所有者已停用。核验后可指定本团队的正常成员接任，不会移交个人空间。",
};
const action = ref<keyof typeof actions>("quota");
const space = shallowRef<Managed>();
const description = computed(() =>
  space.value
    ? space.value.name + " · " + space.value.code + "。" + notes[action.value]
    : "",
);
const targetName = ref(""),
  reason = ref(""),
  quota = ref<number | string>(0);
const { submit, busy, open, revision, conflict, errors, invalid } =
  useSpaceAction({
    invalid_quota: "quota",
    invalid_reason: "verification",
  });
function ask(row: Managed, type: keyof typeof actions) {
  action.value = type;
  space.value = row;
  reason.value = targetName.value = "";
  quota.value = row.quota / 1024 ** 2;
  open.value = true;
}
function commit() {
  const row = space.value;
  if (!row) return;
  const type = action.value;
  if (type === "quota") {
    const amount = Number(quota.value);
    if (
      quota.value === "" ||
      !Number.isFinite(amount) ||
      amount < 0 ||
      amount > 8589934591
    )
      return invalid("quota", "请输入 0 到 8589934591 MB 之间的存储额度。");
  }
  if (type === "replaceOwner") {
    if (!targetName.value.trim())
      return invalid("next-owner", "请输入接任成员的完整账号。");
    if (!reason.value.trim())
      return invalid("verification", "请填写核验理由。");
  }
  void submit(async (signal) => {
    const extra =
      type === "quota"
        ? { quota: Math.round(Number(quota.value) * 1024 ** 2) }
        : type === "replaceOwner"
          ? { targetName: targetName.value.trim(), reason: reason.value.trim() }
          : {};
    await spacesApi.submit(
      "/admin/spaces/" + row.id,
      { action: type, version: row.version, ...extra },
      signal,
    );
    if (signal.aborted) return;
    open.value = false;
    toast.success(actions[type] + "成功");
    revision.value++;
    await refresh();
  });
}
</script>
<template>
  <!-- @vue-generic {Managed} -->
  <SpaceTable
    path="/admin/spaces"
    :revision="revision"
    :disabled="busy"
    placeholder="搜索团队名称、编号或所有者账号"
    empty="没有匹配的团队"
  >
    <template #header>
      <TableHead>团队</TableHead><TableHead>编号</TableHead
      ><TableHead>所有者</TableHead><TableHead>成员数</TableHead
      ><TableHead>使用量 / 额度</TableHead><TableHead>状态</TableHead
      ><TableHead data-table-fixed="right" class="w-24">操作</TableHead>
    </template>
    <template #default="{ row, blocked }">
      <TableCell>{{ row.name }}</TableCell><TableCell>{{ row.code }}</TableCell
      ><TableCell
        >{{ row.ownerName }}
        <StatusBadge v-if="row.ownerDisabled" tone="warning"
          >所有者待处理</StatusBadge
        ></TableCell
      ><TableCell>{{ row.members }}</TableCell
      ><TableCell
        >{{ size(row.bytes) }} /
        {{ row.quota ? size(row.quota) : "不限" }}</TableCell
      >
      <TableCell
        ><StatusBadge :tone="row.status === 'active' ? 'success' : 'neutral'">{{
          statusNames[row.status]
        }}</StatusBadge>
        <StatusBadge v-if="row.restoreRequested" tone="warning"
          >申请恢复</StatusBadge
        >
        {{ row.dissolvedAt ? date(row.dissolvedAt) : "" }}</TableCell
      >
      <TableCell data-table-fixed="right">
        <DropdownMenu>
          <DropdownMenuTrigger as-child
            ><Button
              size="icon-sm"
              variant="ghost"
              :disabled="blocked"
              :aria-label="'管理团队 ' + row.name"
              ><Ellipsis /></Button
          ></DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem @select="ask(row, 'quota')"
              >设置存储额度</DropdownMenuItem
            >
            <DropdownMenuItem
              v-if="row.ownerDisabled && row.status !== 'dissolved'"
              @select="ask(row, 'replaceOwner')"
              >更换所有者</DropdownMenuItem
            >
            <DropdownMenuItem
              v-if="row.status === 'active'"
              variant="destructive"
              @select="ask(row, 'suspend')"
              >停用团队</DropdownMenuItem
            >
            <DropdownMenuItem
              v-if="row.status === 'suspended'"
              @select="ask(row, 'resume')"
              >启用团队</DropdownMenuItem
            >
            <DropdownMenuItem
              v-if="row.status === 'dissolved' && row.restoreRequested"
              @select="ask(row, 'restore')"
              >批准恢复</DropdownMenuItem
            >
          </DropdownMenuContent>
        </DropdownMenu>
      </TableCell>
    </template>
  </SpaceTable>
  <ActionDialog
    v-model:open="open"
    :size="
      action === 'replaceOwner'
        ? 'form'
        : action === 'quota'
          ? 'compact'
          : 'auto'
    "
    :title="actions[action]"
    :description="description"
    :confirm="actions[action]"
    :danger="action === 'suspend' || action === 'replaceOwner'"
    :busy="busy"
    :conflict="conflict"
    @reload="revision++"
    @submit="commit"
  >
    <Field v-if="action === 'quota'" :data-invalid="!!errors.quota">
      <FieldLabel for="quota">存储额度（MB）</FieldLabel>
      <Input
        id="quota"
        v-model="quota"
        type="number"
        min="0"
        step="any"
        max="8589934591"
        required
        :disabled="busy"
        :aria-invalid="!!errors.quota"
        :aria-describedby="errors.quota ? 'quota-error' : 'quota-help'"
        @input="errors.quota = ''"
      />
      <FieldError v-if="errors.quota" id="quota-error">{{
        errors.quota
      }}</FieldError>
      <FieldDescription v-if="space" id="quota-help"
        >当前用量
        {{
          size(space.bytes)
        }}。超过额度后，新增内容会受到限制。</FieldDescription
      >
    </Field>
    <template v-if="action === 'replaceOwner'">
      <Field :data-invalid="!!errors['next-owner']"
        ><FieldLabel for="next-owner">接任成员的完整账号</FieldLabel
        ><Input
          id="next-owner"
          v-model="targetName"
          required
          maxlength="64"
          :disabled="busy"
          :aria-invalid="!!errors['next-owner']"
          :aria-describedby="
            errors['next-owner'] ? 'next-owner-error' : undefined
          "
          @input="errors['next-owner'] = ''"
        /><FieldError v-if="errors['next-owner']" id="next-owner-error">{{
          errors["next-owner"]
        }}</FieldError></Field
      >
      <Field :data-invalid="!!errors.verification"
        ><FieldLabel for="verification">核验理由</FieldLabel
        ><Input
          id="verification"
          v-model="reason"
          maxlength="200"
          required
          :disabled="busy"
          :aria-invalid="!!errors.verification"
          :aria-describedby="
            errors.verification ? 'verification-error' : undefined
          "
          @input="errors.verification = ''"
        /><FieldError v-if="errors.verification" id="verification-error">{{
          errors.verification
        }}</FieldError></Field
      >
    </template>
  </ActionDialog>
</template>
