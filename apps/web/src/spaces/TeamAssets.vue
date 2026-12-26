<script setup lang="ts">
import { computed, ref, shallowRef } from "vue";
import { ArrowLeftRight, History } from "@lucide/vue";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Field, FieldLabel, FieldError } from "@/components/ui/field";
import { TableHead, TableCell } from "@/components/ui/table";
import CredentialInput from "@/components/CredentialInput.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { toast } from "@/lib/feedback";
import { useSpaceAction } from "./useSpaceAction";
import ActionDialog from "./ActionDialog.vue";
import SpaceTable from "./SpaceTable.vue";
import RecipientPicker from "./RecipientPicker.vue";
import { useSpaces, go } from "./context";
import {
  spacesApi,
  spacePath,
  date,
  statusNames,
  type Asset,
  type Transfer,
} from "./api";

defineProps<{ transfers: boolean }>();
const { current: space, user, refresh } = useSpaces();
const selected = ref(new Map<string, Asset>()),
  targetId = ref(""),
  password = ref(""),
  reason = ref("");
const subset = computed(() => [...selected.value.values()]);
const forced = computed(() =>
  subset.value.some((item) => item.ownerId !== user.value.id),
);
const actions = {
  send: "发起交接",
  cancel: "撤销交接",
  accept: "确认接收",
  decline: "拒绝交接",
};
const action = ref<keyof typeof actions>("send");
const transfer = shallowRef<Transfer>();
const { submit, busy, open, revision, conflict, errors } = useSpaceAction({
  invalid_current_password: "force-password",
  reason_required: "transfer-reason",
  invalid_target: "recipient",
});
const controls = computed(
  () =>
    action.value === "send" &&
    (!targetId.value ||
      !selected.value.size ||
      (forced.value && (!password.value || !reason.value.trim()))),
);
const instructions = computed(() => {
  const t = transfer.value;
  if (t)
    return (
      "团队 " +
      space.value.name +
      " · " +
      t.actorName +
      " 向 " +
      t.targetName +
      " 转让" +
      (t.kind === "owner"
        ? "团队所有权。接收后原所有者将成为普通成员。"
        : t.books + " 本文集。接收后由新负责人管理，原导入包不会自动移交。")
    );
  const totals = subset.value.reduce(
    (out, b) => ({
      imports: out.imports + b.imports,
      review: out.review + b.review,
      shares: out.shares + b.shares,
    }),
    { imports: 0, shares: 0, review: 0 },
  );
  return (
    "即将交接 " +
    selected.value.size +
    " 本文集，涉及 " +
    totals.imports +
    " 份导入包、" +
    totals.shares +
    " 条分享和 " +
    totals.review +
    " 条待审核。请先备份有权下载的原件，并核对外链。接收人须在 24 小时内确认。"
  );
});
function canSelect(item: Asset) {
  return (
    item.ownerId === user.value.id ||
    (item.pending && space.value.role === "owner")
  );
}
function choose(item: Asset, on: boolean) {
  if (!canSelect(item)) return;
  if (on) selected.value.set(item.id, item);
  else selected.value.delete(item.id);
}
function ask(type: keyof typeof actions, row?: Transfer) {
  action.value = type;
  transfer.value = row;
  reason.value = password.value = targetId.value = "";
  open.value = true;
}
function confirm() {
  void submit(async (signal) => {
    const type = action.value,
      t = transfer.value;
    if (t) {
      await spacesApi.update(
        space.value.id,
        "transfers/" + t.id,
        { action: type },
        signal,
      );
    } else {
      await spacesApi.update(
        space.value.id,
        "transfers",
        {
          kind: "books",
          targetId: targetId.value,
          reason: reason.value.trim(),
          password: password.value,
          books: subset.value.map(({ id, version }) => ({ id, version })),
        },
        signal,
      );
    }
    if (signal.aborted) return;
    password.value = "";
    open.value = false;
    selected.value.clear();
    toast.success(actions[type] + "成功");
    revision.value++;
    if (type === "send") go("#space/transfers");
    else await refresh();
  });
}
</script>
<template>
  <template v-if="transfers">
    <!-- @vue-generic {Transfer} -->
    <SpaceTable
      :path="spacePath(space.id) + '/transfers'"
      :revision="revision"
      :disabled="busy"
      placeholder="搜索交接双方昵称"
      empty="没有交接记录"
    >
      <template #header>
        <TableHead>交接内容</TableHead><TableHead>发起人</TableHead
        ><TableHead>接收人</TableHead><TableHead>理由</TableHead
        ><TableHead>有效期至</TableHead><TableHead>状态</TableHead
        ><TableHead data-table-fixed="right">操作</TableHead>
      </template>
      <template #default="{ row, blocked }">
        <TableCell>{{
          row.kind === "owner" ? "团队所有权" : row.books + " 本文集"
        }}</TableCell><TableCell>{{ row.actorName }}</TableCell
        ><TableCell>{{ row.targetName }}</TableCell
        ><TableCell class="max-w-64 wrap-anywhere whitespace-normal">{{
          row.reason || "—"
        }}</TableCell
        ><TableCell>{{ date(row.expiresAt) }}</TableCell>
        <TableCell
          ><StatusBadge
            :tone="
              row.status === 'pending'
                ? 'warning'
                : row.status === 'accepted'
                  ? 'success'
                  : 'neutral'
            "
            >{{ statusNames[row.status] }}</StatusBadge
          ></TableCell
        >
        <TableCell data-table-fixed="right">
          <template v-if="row.status === 'pending' && row.targetId === user.id">
            <Button
              variant="outline"
              size="sm"
              :disabled="blocked"
              @click="ask('accept', row)"
              >接收</Button
            >
            <Button
              variant="ghost"
              size="sm"
              :disabled="blocked"
              @click="ask('decline', row)"
              >拒绝</Button
            >
          </template>
          <Button
            v-else-if="row.status === 'pending' && row.actorId === user.id"
            variant="outline"
            size="sm"
            :disabled="blocked"
            @click="ask('cancel', row)"
            >撤销</Button
          ><span v-else>—</span>
        </TableCell>
      </template>
    </SpaceTable>
  </template>
  <template v-else>
    <!-- @vue-generic {Asset} -->
    <SpaceTable
      :path="spacePath(space.id) + '/assets'"
      :revision="revision"
      :disabled="busy"
      placeholder="搜索文集或负责人昵称"
      empty="没有匹配的文集"
      @loaded="selected.clear()"
    >
      <template #actions="{ blocked }">
        <Button :disabled="blocked || !selected.size" @click="ask('send')"
          ><ArrowLeftRight />交接所选文集（{{ selected.size }}）</Button
        >
        <Button variant="outline" @click="go('#space/transfers')"
          ><History />交接记录</Button
        >
        <span class="text-sm text-muted-foreground"
          >可选择当前页中你负责的文集。团队所有者还可交接待接管文集。</span
        >
      </template>
      <template #header>
        <TableHead>选择</TableHead><TableHead>文集</TableHead
        ><TableHead>负责人</TableHead><TableHead>状态</TableHead
        ><TableHead>分享</TableHead><TableHead>待审核</TableHead
        ><TableHead>导入包</TableHead>
      </template>
      <template #default="{ row, blocked }">
        <TableCell
          ><Checkbox
            :model-value="selected.has(row.id)"
            :aria-label="'选择' + (row.name || row.id)"
            :disabled="blocked || !canSelect(row)"
            @update:model-value="choose(row, $event === true)"
        /></TableCell>
        <TableCell>{{
          row.name || "受限文集 · " + row.id.slice(-8)
        }}</TableCell>
        <TableCell>{{ row.ownerName }}</TableCell>
        <TableCell
          ><StatusBadge v-if="row.pending" tone="warning">待接管</StatusBadge>
          {{
            row.deleted ? "回收站" : row.archived ? "已归档" : "正常"
          }}</TableCell
        >
        <TableCell>{{ row.shares }}</TableCell><TableCell>{{
          row.review
        }}</TableCell
        ><TableCell>{{ row.imports }}</TableCell>
      </template>
    </SpaceTable>
  </template>
  <ActionDialog
    v-model:open="open"
    :size="action === 'send' ? 'form' : 'auto'"
    :title="actions[action]"
    :description="instructions"
    :confirm="actions[action]"
    :busy="busy"
    :blocked="controls"
    :conflict="conflict"
    @reload="revision++"
    @submit="confirm"
  >
    <template v-if="action === 'send'">
      <RecipientPicker
        v-if="open"
        v-model="targetId"
        :field-error="errors.recipient"
        @update:model-value="errors.recipient = ''"
      />
      <Field :data-invalid="!!errors['transfer-reason']"
        ><FieldLabel for="transfer-reason"
          >交接理由{{ forced ? "（必填）" : "（选填）" }}</FieldLabel
        ><Input
          id="transfer-reason"
          v-model="reason"
          :required="forced"
          :disabled="busy"
          maxlength="200"
          :aria-invalid="!!errors['transfer-reason']"
          :aria-describedby="
            errors['transfer-reason'] ? 'transfer-reason-error' : undefined
          "
          @input="errors['transfer-reason'] = ''"
        /><FieldError
          v-if="errors['transfer-reason']"
          id="transfer-reason-error"
          >{{ errors["transfer-reason"] }}</FieldError
        ></Field
      >
      <Field v-if="forced" :data-invalid="!!errors['force-password']"
        ><FieldLabel for="force-password">当前账号密码</FieldLabel
        ><CredentialInput
          id="force-password"
          v-model="password"
          kind="password"
          autocomplete="current-password"
          :disabled="busy"
          required
          :aria-invalid="!!errors['force-password']"
          :aria-describedby="
            errors['force-password'] ? 'force-password-error' : undefined
          "
          @input="errors['force-password'] = ''"
        /><FieldError
          v-if="errors['force-password']"
          id="force-password-error"
          >{{ errors["force-password"] }}</FieldError
        ></Field
      >
    </template>
  </ActionDialog>
</template>
