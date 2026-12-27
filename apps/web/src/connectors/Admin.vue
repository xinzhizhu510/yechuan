<script setup lang="ts">
import { computed, ref, watch, useTemplateRef } from "vue";
import PageColumn from "@/components/PageColumn.vue";
import { Tabs, TabsList, TabsTrigger, TabsContent } from "@/components/ui/tabs";
import { useSpaces } from "@/spaces/context";
import AdminPolicy from "./AdminPolicy.vue";
import AdminGrants from "./AdminGrants.vue";
import Operations from "./Operations.vue";
import type { Level } from "./types";
const props = defineProps<{ level: Level }>();
const { current } = useSpaces();
const scope = computed(() =>
  props.level === "team" ? current.value.id : "platform",
);
const policy = useTemplateRef("policy");
const tab = ref("settings");
watch(scope, () => (tab.value = "settings"));
async function choose(v: string | number) {
  if (typeof v !== "string" || v === tab.value) return;
  if (policy.value && !(await policy.value.leave())) return;
  tab.value = v;
}
</script>
<template>
  <Tabs
    :key="scope"
    :model-value="tab"
    @update:model-value="choose"
    class="min-h-0 min-w-0 flex-1 gap-6 [@media(max-height:540px)]:gap-3"
  >
    <PageColumn class="shrink-0"
      ><TabsList class="max-w-full" aria-label="助手管理"
        ><TabsTrigger value="settings">{{
          level === "team" ? "团队策略" : "接入策略"
        }}</TabsTrigger
        ><TabsTrigger value="grants">授权管理</TabsTrigger
        ><TabsTrigger value="events">调用审计</TabsTrigger></TabsList
      ></PageColumn
    >
    <TabsContent value="settings" class="flex min-h-0 min-w-0 flex-col"
      ><AdminPolicy ref="policy" :level="level"
    /></TabsContent>
    <TabsContent value="grants" class="flex min-h-0 min-w-0 flex-col"
      ><AdminGrants :level="level"
    /></TabsContent>
    <TabsContent value="events" class="flex min-h-0 min-w-0 flex-col"
      ><Operations :level="level"
    /></TabsContent>
  </Tabs>
</template>
