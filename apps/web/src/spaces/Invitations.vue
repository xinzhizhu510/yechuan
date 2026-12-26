<script setup lang="ts">
import { computed, ref, shallowRef } from "vue";
import { Plus, Copy } from "@lucide/vue";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import {
  Field,
  FieldLabel,
  FieldDescription,
  FieldError,
} from "@/components/ui/field";
import { TableHead, TableCell } from "@/components/ui/table";
import OptionSelect from "@/components/OptionSelect.vue";
import { SelectItem } from "@/components/ui/select";
import { toast } from "@/lib/feedback";
import { vMotion } from "@/lib/motion";
import StatusBadge from "@/components/StatusBadge.vue";
import ActionDialog from "./ActionDialog.vue";
import SpaceTable from "./SpaceTable.vue";
import { useSpaceAction } from "./useSpaceAction";
import {
  spacesApi,
  spacePath,
  date,
  kinds,
  statusNames,
  type Invite,
  type Application,
} from "./api";
import { inviteLink, label } from "./model";
import { useSpaces } from "./context";
const props = defineProps<{ outgoing: boolean; requests: boolean }>();
const { current: space, switchTo, refresh, user } = useSpaces();
const path = computed(
  () =>
    (props.outgoing ? spacePath(space.value.id) + "/" : "/space-") +
    (props.requests ? "requests" : "invites"),
);
const { submit, busy, open, revision, conflict, errors, invalid } =
  useSpaceAction();
const actions = {
  create: "创建邀请",
  revoke: "撤销邀请",
  join: "接受邀请",
  decline: "拒绝邀请",
  approve: "通过申请",
  reject: "驳回申请",
  withdraw: "撤回申请",
} as const;
const action = ref<keyof typeof actions>("create");
const selected = shallowRef<Invite | Application>();
const days = ref("7"),
  seats = ref<number | string>(1),
  kind = ref<Invite["kind"]>("review"),
  name = ref(""),
  code = ref("");
const link = computed(() =>
  inviteLink(location.origin, location.pathname, code.value),
);
const description = computed(() => {
  if (code.value) return "邀请码只在这里完整显示一次，请通过可信的方式转发。";
  const target = selected.value;
  if (!target)
    return (
      "邀请加入 " +
      label(space.value) +
      "。受邀人将以普通成员身份加入，无额外文集权限。"
    );
  const recipient = target.spaceName + " · " + target.spaceCode;
  if (action.value === "join")
    return (
      "你将以 " +
      user.value.name +
      " 的身份加入 " +
      recipient +
      "，可阅读该团队全员可见的已发布文档。"
    );
  if (action.value === "revoke")
    return "撤销 " + recipient + " 的此条邀请后，持有人不能再通过它加入团队。";
  if ("reason" in target && props.outgoing)
    return (
      "确认" +
      actions[action.value] +
      "？申请人 " +
      target.name +
      "，团队 " +
      recipient +
      "。"
    );
  return "确认对 " + recipient + " 执行「" + actions[action.value] + "」？";
});
function ask(type: keyof typeof actions, row?: Invite | Application) {
  action.value = type;
  selected.value = row;
  name.value = code.value = "";
  days.value = "7";
  seats.value = 1;
  kind.value = space.value.allowCodes ? "review" : "target";
  open.value = true;
}
function send() {
  if (code.value) return;
  if (action.value === "create") {
    if (kind.value === "target" && !name.value.trim())
      return invalid("invite-user", "请输入受邀人的完整登录账号。");
    const count = Number(seats.value);
    if (
      kind.value === "review" &&
      (!Number.isInteger(count) || count < 1 || count > 1000)
    )
      return invalid("invite-seats", "请输入 1 到 1000 之间的整数。");
  }
  void submit(async (signal) => {
    const type = action.value;
    const row = selected.value;
    if (type === "create") {
      const result = await spacesApi.invite(
        space.value.id,
        {
          kind: kind.value,
          days: Number(days.value),
          seats: kind.value === "review" ? Number(seats.value) : 1,
          name: kind.value === "target" ? name.value.trim() : "",
        },
        signal,
      );
      if (signal.aborted) return;
      code.value = result.code;
      revision.value++;
      return;
    }
    if (!row) return;
    if (type === "join") {
      const result = await spacesApi.join({ inviteId: row.id }, signal);
      if (signal.aborted) return;
      open.value = false;
      toast.success("已加入团队");
      await switchTo(result.id, "");
      return;
    }
    const decision = type === "approve" || type === "reject";
    await spacesApi.submit(
      path.value + "/" + row.id + (decision ? "" : "/" + type),
      decision ? { action: type } : {},
      signal,
    );
    if (signal.aborted) return;
    open.value = false;
    toast.success(actions[type] + "成功");
    revision.value++;
    await refresh();
  });
}
async function copy(value: string) {
  try {
    await navigator.clipboard.writeText(value);
    toast.success("已复制");
  } catch {
    toast.error("请选中内容后手动复制。");
  }
}
</script>
<template>
  <!-- @vue-generic {Invite|Application} -->
  <SpaceTable
    :path="path"
    :empty="requests ? '还没有加入申请' : '还没有邀请'"
    :disabled="busy"
    :revision="revision"
    :placeholder="
      outgoing ? (requests ? '搜索申请人' : '搜索邀请人') : '搜索团队名称'
    "
  >
    <template #actions v-if="outgoing && !requests">
      <Button :disabled="busy" @click="ask('create')"><Plus />邀请成员</Button>
      <span class="text-sm text-muted-foreground"
        >定向邀请不会透露目标账号是否存在。</span
      >
    </template>
    <template #header>
      <TableHead v-if="!outgoing">团队</TableHead>
      <TableHead v-if="requests && outgoing">申请人</TableHead>
      <TableHead v-if="requests">申请说明</TableHead>
      <template v-else>
        <TableHead>邀请人</TableHead><TableHead>方式</TableHead
        ><TableHead>已用名额</TableHead><TableHead>有效期至</TableHead>
      </template>
      <TableHead>创建时间</TableHead><TableHead>状态</TableHead
      ><TableHead data-table-fixed="right">操作</TableHead>
    </template>
    <template #default="{ row, blocked }">
      <TableCell v-if="!outgoing"
        >{{ row.spaceName }} · {{ row.spaceCode }}</TableCell
      >
      <template v-if="'reason' in row">
        <TableCell v-if="outgoing"
          >{{ row.nickname || row.name }} · {{ row.name }}</TableCell
        >
        <TableCell class="max-w-72 wrap-anywhere whitespace-normal">{{
          row.reason || "—"
        }}</TableCell>
      </template>
      <template v-else>
        <TableCell>{{ row.inviter }}</TableCell><TableCell>{{
          kinds[row.kind]
        }}</TableCell
        ><TableCell>{{ row.used }} / {{ row.seats }}</TableCell
        ><TableCell>{{ date(row.expiresAt) }}</TableCell>
      </template>
      <TableCell>{{ date(row.createdAt) }}</TableCell>
      <TableCell
        ><StatusBadge
          :tone="
            row.status === 'pending'
              ? 'warning'
              : row.status === 'approved'
                ? 'success'
                : 'neutral'
          "
          >{{ statusNames[row.status] }}</StatusBadge
        ></TableCell
      >
      <TableCell data-table-fixed="right">
        <template v-if="row.status === 'pending'">
          <template v-if="requests && outgoing">
            <Button
              size="sm"
              variant="outline"
              :disabled="blocked"
              @click="ask('approve', row)"
              >通过</Button
            >
            <Button
              size="sm"
              variant="ghost"
              :disabled="blocked"
              @click="ask('reject', row)"
              >驳回</Button
            >
          </template>
          <Button
            v-else-if="requests"
            size="sm"
            variant="outline"
            :disabled="blocked"
            @click="ask('withdraw', row)"
            >撤回</Button
          >
          <Button
            v-else-if="outgoing"
            size="sm"
            variant="outline"
            :disabled="blocked"
            @click="ask('revoke', row)"
            >撤销</Button
          >
          <template v-else>
            <Button
              size="sm"
              variant="outline"
              :disabled="blocked"
              @click="ask('join', row)"
              >接受</Button
            >
            <Button
              size="sm"
              variant="ghost"
              :disabled="blocked"
              @click="ask('decline', row)"
              >拒绝</Button
            >
          </template>
        </template>
        <Button
          v-else-if="!outgoing && row.status === 'approved'"
          size="sm"
          variant="outline"
          :disabled="blocked"
          @click="switchTo(row.spaceId, '')"
          >进入团队</Button
        >
        <span v-else>—</span>
      </TableCell>
    </template>
  </SpaceTable>
  <ActionDialog
    v-model:open="open"
    :size="action === 'create' ? 'form' : 'auto'"
    :title="code ? '邀请已创建' : actions[action]"
    :description="description"
    :confirm="code ? '' : actions[action]"
    :busy="busy"
    :danger="!['create', 'approve', 'join'].includes(action)"
    :conflict="conflict"
    @reload="revision++"
    @submit="send"
  >
    <div v-if="code" v-motion:layout class="grid min-w-0 gap-4">
      <Field
        v-for="part in [
          { name: '邀请链接', value: link },
          { name: '邀请码', value: code },
        ]"
        :key="part.name"
      >
        <FieldLabel :for="part.name">{{ part.name }}</FieldLabel>
        <div class="flex gap-2">
          <Input
            :id="part.name"
            :model-value="part.value"
            readonly
            @focus="($event.target as HTMLInputElement).select()"
          /><Button
            type="button"
            variant="outline"
            :aria-label="'复制' + part.name"
            @click="copy(part.value)"
            ><Copy />复制</Button
          >
        </div>
      </Field>
    </div>
    <template v-else-if="action === 'create'">
      <Field
        ><FieldLabel for="invite-kind">加入方式</FieldLabel>
        <OptionSelect id="invite-kind" v-model="kind" :disabled="busy">
          <SelectItem v-if="space.allowCodes" value="review"
            >持码申请，管理员审批</SelectItem
          >
          <SelectItem value="target">定向邀请，受邀账号确认</SelectItem>
          <SelectItem v-if="space.allowCodes" value="direct"
            >单次直接加入</SelectItem
          >
        </OptionSelect>
        <FieldDescription v-if="kind === 'direct'"
          >首位确认的持码人将直接加入，请勿公开转发。</FieldDescription
        >
      </Field>
      <Field v-if="kind === 'target'" :data-invalid="!!errors['invite-user']"
        ><FieldLabel for="invite-user">完整登录账号</FieldLabel
        ><Input
          id="invite-user"
          v-model="name"
          required
          maxlength="64"
          :disabled="busy"
          autocomplete="off"
          :aria-invalid="!!errors['invite-user']"
          :aria-describedby="
            errors['invite-user'] ? 'invite-user-error' : undefined
          "
          @input="errors['invite-user'] = ''"
        /><FieldError v-if="errors['invite-user']" id="invite-user-error">{{
          errors["invite-user"]
        }}</FieldError></Field
      >
      <Field v-if="kind === 'review'" :data-invalid="!!errors['invite-seats']"
        ><FieldLabel for="invite-seats">最多加入人数</FieldLabel
        ><Input
          id="invite-seats"
          type="number"
          min="1"
          max="1000"
          step="1"
          v-model="seats"
          required
          :disabled="busy"
          :aria-invalid="!!errors['invite-seats']"
          :aria-describedby="
            errors['invite-seats'] ? 'invite-seats-error' : undefined
          "
          @input="errors['invite-seats'] = ''"
        /><FieldError v-if="errors['invite-seats']" id="invite-seats-error">{{
          errors["invite-seats"]
        }}</FieldError></Field
      >
      <Field
        ><FieldLabel for="invite-days">有效期</FieldLabel
        ><OptionSelect id="invite-days" v-model="days" :disabled="busy">
          <SelectItem value="1">24 小时</SelectItem
          ><SelectItem value="7">7 天</SelectItem
          ><SelectItem value="30">30 天</SelectItem>
        </OptionSelect></Field
      >
    </template>
  </ActionDialog>
</template>
