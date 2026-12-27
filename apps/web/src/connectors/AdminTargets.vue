<script setup lang="ts">
import { ref, computed } from "vue";
import { Checkbox } from "@/components/ui/checkbox";
import { Button } from "@/components/ui/button";
import { TableCell, TableHead } from "@/components/ui/table";
import { FieldDescription } from "@/components/ui/field";
import {
  Dialog,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "@/components/ui/dialog";
import DialogLayout from "@/components/DialogLayout.vue";
import SpaceTable from "@/spaces/SpaceTable.vue";
import { spacePath, type Member, type Asset } from "@/spaces/api";
import { useSpaces } from "@/spaces/context";
const props = defineProps<{
  kind: "users" | "books";
  disabled: boolean;
  readOnly: boolean;
}>();
const ids = defineModel<string[]>({ required: true });
const { current } = useSpaces();
const open = ref(false);
const selected = ref<string[]>([]);
const members = computed(() => props.kind === "users");
const caption = computed(() => (members.value ? "团队成员" : "团队文集"));
function choose() {
  selected.value = [...ids.value];
  open.value = true;
}
function accept() {
  ids.value = [...selected.value];
  open.value = false;
}
type Row = Member | Asset;
function inactive(row: Row) {
  return "disabled" in row
    ? row.disabled || row.status !== "active"
    : row.deleted;
}
function toggle(row: Row, checked: boolean) {
  if (checked) selected.value.push(row.id);
  else selected.value = selected.value.filter((id) => id !== row.id);
}
</script>
<template>
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div class="grid gap-1">
      <h3 class="text-sm font-medium">允许的{{ caption }}</h3>
      <FieldDescription>{{
        ids.length
          ? "已指定 " + ids.length + " 项"
          : "全部" + caption + "，含以后新增的内容"
      }}</FieldDescription>
    </div>
    <Button
      type="button"
      variant="outline"
      size="sm"
      :disabled="disabled"
      @click="choose"
      >{{ readOnly ? "查看" : "选择" }}{{ caption }}</Button
    >
  </div>
  <Dialog v-model:open="open">
    <DialogLayout size="workspace">
      <DialogHeader
        ><DialogTitle>{{ caption }}</DialogTitle>
        <DialogDescription
          >未勾选时允许全部{{ caption }}。最多选择 1000
          项，保存策略后生效。</DialogDescription
        ></DialogHeader
      >
      <!-- @vue-generic {Row} -->
      <SpaceTable
        :path="spacePath(current.id) + (members ? '/members' : '/assets')"
        :placeholder="members ? '搜索成员昵称或账号' : '搜索文集或负责人昵称'"
        empty="没有匹配的选项"
      >
        <template #header
          ><TableHead>选择</TableHead
          ><TableHead>{{ members ? "昵称" : "文集" }}</TableHead
          ><TableHead>{{ members ? "账号" : "负责人" }}</TableHead
          ><TableHead>状态</TableHead></template
        >
        <template #default="{ row, blocked }">
          <TableCell
            ><Checkbox
              :model-value="selected.includes(row.id)"
              :disabled="
                blocked ||
                readOnly ||
                (!selected.includes(row.id) &&
                  (inactive(row) || selected.length >= 1000))
              "
              :aria-label="'选择 ' + (row.name || row.id.slice(-8))"
              @update:model-value="toggle(row, $event === true)"
          /></TableCell>
          <TableCell>{{
            "nickname" in row
              ? row.nickname || row.name
              : row.name || "受限文集 · " + row.id.slice(-8)
          }}</TableCell>
          <TableCell>{{
            "ownerName" in row ? row.ownerName : row.name
          }}</TableCell>
          <TableCell>{{
            inactive(row)
              ? "不可用"
              : "archived" in row && row.archived
                ? "已归档"
                : "正常"
          }}</TableCell>
        </template>
      </SpaceTable>
      <DialogFooter class="flex-row flex-wrap items-center">
        <span class="mr-auto text-sm">{{
          selected.length ? "已选 " + selected.length + " 项" : "允许全部"
        }}</span>
        <Button
          v-if="!readOnly"
          variant="ghost"
          :disabled="!selected.length"
          @click="selected = []"
          >清空选择</Button
        >
        <Button variant="outline" @click="open = false">{{
          readOnly ? "关闭" : "取消"
        }}</Button>
        <Button v-if="!readOnly" @click="accept">确定</Button>
      </DialogFooter>
    </DialogLayout>
  </Dialog>
</template>
