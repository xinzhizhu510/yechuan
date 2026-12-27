<script setup lang="ts">
import { reactive } from "vue";
import { TableHead, TableCell } from "@/components/ui/table";
import DateRangeField from "@/components/DateRangeField.vue";
import OptionSelect from "@/components/OptionSelect.vue";
import { SelectItem } from "@/components/ui/select";
import SpaceTable from "./SpaceTable.vue";
import { spacePath, date, type Audit } from "./api";
import { useSpaces } from "./context";
const { current: space } = useSpaces();
const filters = reactive<{
  from: string | null;
  to: string | null;
  action: string | null;
}>({ from: null, to: null, action: null });
const actions: Record<string, string> = {
  "connector.policy": "修改助手接入策略",
  "connector.revoke": "收回团队助手授权",
  "ai.settings": "修改 AI 模型设置",
  "ai.member": "修改成员 AI 权限",
  "space.create": "创建团队",
  "space.settings": "修改设置",
  "space.member.update": "修改成员权限",
  "space.member.suspend": "停用成员",
  "space.member.resume": "恢复成员",
  "space.member.remove": "移除成员",
  "space.member.leave": "退出团队",
  "space.invite.create": "创建邀请",
  "space.invite.revoke": "撤销邀请",
  "space.invite.decline": "拒绝邀请",
  "space.invite.accept": "接受邀请",
  "space.request.create": "提交申请",
  "space.request.approve": "通过申请",
  "space.request.reject": "驳回申请",
  "space.request.withdraw": "撤回申请",
  "space.transfer.owner": "转让团队",
  "space.transfer.books": "交接文集",
  "space.transfer.accept": "接收交接",
  "space.transfer.decline": "拒绝交接",
  "space.transfer.cancel": "撤销交接",
  "space.lifecycle.dissolve": "解散团队",
  "space.lifecycle.restore": "申请恢复",
  "space.platform.suspend": "平台停用",
  "space.platform.resume": "平台启用",
  "space.platform.restore": "平台恢复团队",
  "space.platform.quota": "调整额度",
  "space.platform.replaceOwner": "更换所有者",
};
</script>
<template>
  <!-- @vue-generic {Audit} -->
  <SpaceTable
    :path="spacePath(space.id) + '/audit'"
    placeholder="搜索操作者"
    empty="没有匹配的操作"
    :filters="filters"
    @reset="filters.from = filters.to = filters.action = null"
  >
    <template #filters>
      <DateRangeField
        v-model:from="filters.from"
        v-model:to="filters.to"
        class="order-first"
      />
      <OptionSelect
        class="w-full"
        aria-label="操作类型"
        v-model="filters.action"
        placeholder="全部操作"
        clearable
      >
        <SelectItem
          v-for="(title, value) in actions"
          :key="value"
          :value="value"
          >{{ title }}</SelectItem
        >
      </OptionSelect>
    </template>
    <template #header
      ><TableHead>时间</TableHead><TableHead>操作者</TableHead
      ><TableHead>操作</TableHead><TableHead>对象编号</TableHead></template
    >
    <template #default="{ row }">
      <TableCell>{{ date(row.createdAt) }}</TableCell><TableCell>{{
        row.actorName
      }}</TableCell
      ><TableCell>{{ actions[row.action] || row.action }}</TableCell
      ><TableCell>{{ row.targetId || "—" }}</TableCell>
    </template>
  </SpaceTable>
</template>
