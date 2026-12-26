<script setup lang="ts">
import { ref, useTemplateRef } from "vue";
import { RefreshCw } from "@lucide/vue";
import { Button } from "@/components/ui/button";
import OptionSelect from "@/components/OptionSelect.vue";
import { SelectItem } from "@/components/ui/select";
import { useSpaces } from "@/spaces/context";
import UsageTable from "./UsageTable.vue";
import type { UsageScope } from "./api";

const { current: space, user } = useSpaces();
const scope = ref<UsageScope>("mine");
const table = useTemplateRef<InstanceType<typeof UsageTable>>("table");
</script>
<template>
  <div class="flex h-9 shrink-0 items-center gap-2">
    <OptionSelect
      v-if="space.role !== 'member' || user.admin"
      v-model="scope"
      class="w-32"
      aria-label="用量范围"
    >
      <SelectItem value="mine">我的调用</SelectItem>
      <SelectItem v-if="space.role !== 'member'" value="space">{{
        space.personal ? "个人空间" : "当前团队"
      }}</SelectItem>
      <SelectItem v-if="user.admin" value="platform">全站调用</SelectItem>
    </OptionSelect>
    <h2 v-else class="text-base font-medium">我的调用</h2>
    <Button
      type="button"
      variant="outline"
      :disabled="!table || table.loading"
      @click="table?.load()"
      ><RefreshCw />刷新</Button
    >
  </div>
  <!-- 保留范围选择器和焦点。只有统计与列表按授权范围重建，中止旧请求并重置分页。 -->
  <UsageTable ref="table" :key="scope" :scope="scope" />
</template>
