<script setup lang="ts">
import { computed, ref, shallowRef } from "vue";
import { Ellipsis, UserRoundPlus } from "@lucide/vue";
import { TableHead, TableCell } from "@/components/ui/table";
import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import {
  Field,
  FieldError,
  FieldLabel,
  FieldContent,
  FieldDescription,
} from "@/components/ui/field";
import OptionSelect from "@/components/OptionSelect.vue";
import { SelectItem } from "@/components/ui/select";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import CredentialInput from "@/components/CredentialInput.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import PermissionDialog from "@/ai/admin/PermissionDialog.vue";
import { toast } from "@/lib/feedback";
import { useSpaceAction } from "./useSpaceAction";
import SpaceTable from "./SpaceTable.vue";
import ActionDialog from "./ActionDialog.vue";
import { useSpaces, go } from "./context";
import { spacesApi, spacePath, date, roleNames, type Member } from "./api";

const { current: space, user } = useSpaces();
const path = computed(() => spacePath(space.value.id) + "/members");
const manager = computed(() => space.value.role !== "member");
const owner = computed(() => space.value.role === "owner");
const actions = {
  update: "修改权限",
  remove: "移除成员",
  suspend: "停用成员",
  resume: "恢复成员",
  owner: "转让团队所有权",
} as const;
type Action = keyof typeof actions;
const aiOpen = ref(false);
const aiMember = shallowRef<Member>();
function canManageAi(row: Member) {
  return owner.value && row.status === "active" && !row.disabled;
}
const selected = shallowRef<Member>(),
  action = ref<Action>("update");
const role = ref<Member["role"]>("member"),
  canCreate = ref(false),
  password = ref("");
const { submit, busy, open, revision, conflict, errors, invalid } =
  useSpaceAction({
    invalid_current_password: "transfer-password",
  });
function eligible(row: Member) {
  return (
    manager.value &&
    row.id !== user.value.id &&
    row.role !== "owner" &&
    (owner.value || row.role === "member")
  );
}
const instructions = computed(() => {
  const m = selected.value;
  if (!m) return "";
  return (
    space.value.name +
    " · " +
    m.name +
    "。" +
    {
      update:
        "团队管理员可以管理普通成员、审核申请和邀请成员。团队角色不会授予私有文集阅读权。",
      suspend:
        "立即停止此成员访问本团队，现有账号与其他团队不受影响。该成员负责 " +
        m.books +
        " 本文集。",
      resume: "恢复此成员访问团队的权限。请核对成员原有文集授权。",
      remove:
        "撤销此成员的团队身份、文集授权与分享。其负责的 " +
        m.books +
        " 本文集需由团队所有者安排交接。重新加入不会恢复旧权限。",
      owner:
        "对方确认后成为团队所有者，你将变为普通成员。此操作不会移交你负责的文集。新申请会撤销旧的所有权转让。",
    }[action.value]
  );
});
function ask(row: Member, type: Action) {
  if (!eligible(row)) return;
  selected.value = row;
  action.value = type;
  role.value = row.role;
  canCreate.value = row.canCreate;
  password.value = "";
  open.value = true;
}
function save() {
  const target = selected.value;
  if (!target || !eligible(target)) return;
  if (action.value === "owner" && !password.value)
    return invalid("transfer-password", "请输入当前账号密码。");
  void submit(async (signal) => {
    const type = action.value;
    if (type === "owner") {
      await spacesApi.update(
        space.value.id,
        "transfers",
        { kind: "owner", targetId: target.id, password: password.value },
        signal,
      );
    } else {
      await spacesApi.update(
        space.value.id,
        "members/" + target.id,
        {
          action: type,
          version: target.version,
          ...(type === "update"
            ? { role: role.value, canCreate: canCreate.value }
            : {}),
        },
        signal,
      );
    }
    if (signal.aborted) return;
    password.value = "";
    open.value = false;
    toast.success(
      type === "owner" ? "已发起转让，等待对方确认" : actions[type] + "成功",
    );
    revision.value++;
    if (type === "owner") go("#space/transfers");
  });
}
</script>
<template>
  <!-- @vue-generic {Member} -->
  <SpaceTable
    :path="path"
    placeholder="搜索昵称或账号"
    empty="没有匹配的成员"
    :disabled="busy"
    :revision="revision"
  >
    <template v-if="manager" #actions>
      <Button @click="go('#space/invites')"><UserRoundPlus />邀请成员</Button>
      <Button variant="outline" @click="go('#space/requests')">审批申请</Button>
      <Button variant="outline" @click="go('#space/assets')">团队资产</Button>
    </template>
    <template #header>
      <TableHead>成员</TableHead><TableHead>账号</TableHead
      ><TableHead>角色</TableHead><TableHead>状态</TableHead
      ><TableHead>创建文集</TableHead
      ><TableHead v-if="manager">负责文集</TableHead
      ><TableHead>加入时间</TableHead
      ><TableHead v-if="manager" data-table-fixed="right" class="w-24"
        >操作</TableHead
      >
    </template>
    <template #default="{ row, blocked }">
      <TableCell
        >{{ row.nickname || row.name }}
        {{ row.id === user.id ? "（我）" : "" }}</TableCell
      ><TableCell>{{ row.name }}</TableCell>
      <TableCell>{{ roleNames[row.role] }}</TableCell>
      <TableCell
        ><StatusBadge
          :tone="
            row.disabled || row.status === 'suspended' ? 'neutral' : 'success'
          "
          >{{
            row.disabled
              ? "平台已停用"
              : row.status === "suspended"
                ? "团队已停用"
                : "正常"
          }}</StatusBadge
        ></TableCell
      >
      <TableCell>{{
        row.role !== "member" || row.canCreate ? "允许" : "未授权"
      }}</TableCell>
      <TableCell v-if="manager">{{ row.books }}</TableCell>
      <TableCell>{{ date(row.joinedAt) }}</TableCell>
      <TableCell v-if="manager" data-table-fixed="right">
        <DropdownMenu v-if="eligible(row) || canManageAi(row)">
          <DropdownMenuTrigger as-child
            ><Button
              variant="ghost"
              size="icon-sm"
              :aria-label="'管理成员 ' + row.name"
              :disabled="blocked"
              ><Ellipsis /></Button
          ></DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem
              v-if="canManageAi(row)"
              @select="
                aiMember = row;
                aiOpen = true;
              "
              >AI 写作权限</DropdownMenuItem
            >
            <template
              v-if="eligible(row) && row.status === 'active' && !row.disabled"
            >
              <DropdownMenuItem @select="ask(row, 'update')"
                >修改权限</DropdownMenuItem
              >
              <DropdownMenuItem v-if="owner" @select="ask(row, 'owner')"
                >转让团队所有权</DropdownMenuItem
              >
              <DropdownMenuItem @select="ask(row, 'suspend')"
                >停用成员</DropdownMenuItem
              >
            </template>
            <DropdownMenuItem
              v-if="row.status === 'suspended' && !row.disabled"
              @select="ask(row, 'resume')"
              >恢复成员</DropdownMenuItem
            >
            <DropdownMenuItem
              v-if="eligible(row)"
              variant="destructive"
              @select="ask(row, 'remove')"
              >移除成员</DropdownMenuItem
            >
          </DropdownMenuContent> </DropdownMenu
        ><span v-else>—</span>
      </TableCell>
    </template>
  </SpaceTable>
  <PermissionDialog
    v-model:open="aiOpen"
    :target="
      aiMember
        ? { kind: 'member', id: aiMember.id, name: aiMember.name }
        : undefined
    "
    :disabled="!aiMember || !canManageAi(aiMember)"
    @refresh="revision++"
  />
  <ActionDialog
    v-model:open="open"
    :size="action === 'update' || action === 'owner' ? 'compact' : 'auto'"
    :title="actions[action]"
    :description="instructions"
    :confirm="actions[action]"
    :danger="action === 'remove' || action === 'suspend'"
    :busy="busy"
    :conflict="conflict"
    @reload="revision++"
    @submit="save"
  >
    <template v-if="action === 'update'">
      <Field v-if="owner"
        ><FieldLabel for="member-role">团队角色</FieldLabel>
        <OptionSelect id="member-role" v-model="role" :disabled="busy"
          ><SelectItem value="member">成员</SelectItem
          ><SelectItem value="admin">管理员</SelectItem></OptionSelect
        >
      </Field>
      <Field orientation="horizontal"
        ><FieldContent
          ><FieldLabel for="member-create">允许创建文集</FieldLabel
          ><FieldDescription
            >管理员默认可以创建文集。</FieldDescription
          ></FieldContent
        >
        <Switch
          id="member-create"
          :disabled="busy || role === 'admin'"
          :model-value="role === 'admin' || canCreate"
          @update:model-value="canCreate = $event"
        />
      </Field>
    </template>
    <Field
      v-if="action === 'owner'"
      :data-invalid="!!errors['transfer-password']"
      ><FieldLabel for="transfer-password">当前账号密码</FieldLabel
      ><CredentialInput
        id="transfer-password"
        v-model="password"
        kind="password"
        autocomplete="current-password"
        required
        :disabled="busy"
        :aria-invalid="!!errors['transfer-password']"
        :aria-describedby="
          errors['transfer-password'] ? 'transfer-password-error' : undefined
        "
        @input="errors['transfer-password'] = ''"
      /><FieldError
        v-if="errors['transfer-password']"
        id="transfer-password-error"
        >{{ errors["transfer-password"] }}</FieldError
      ></Field
    >
  </ActionDialog>
</template>
