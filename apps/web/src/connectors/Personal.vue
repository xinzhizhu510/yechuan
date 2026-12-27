<script setup lang="ts">
import {
  ref,
  shallowRef,
  onMounted,
  onScopeDispose,
  computed,
  useTemplateRef,
  watch,
} from "vue";
import { Plus } from "@lucide/vue";
import { useEventListener } from "@vueuse/core";
import { message, transientFailure } from "@/api";
import { toast } from "@/lib/feedback";
import { useSpaces } from "@/spaces/context";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { ScrollArea } from "@/components/ui/scroll-area";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Skeleton } from "@/components/ui/skeleton";
import LoadError from "@/components/LoadError.vue";
import PageColumn from "@/components/PageColumn.vue";
import { connectors } from "./api";
import type { Overview } from "./types";
import Devices from "./Devices.vue";
import Operations from "./Operations.vue";
import WritingRules from "./WritingRules.vue";
import TemplateList from "./TemplateList.vue";
const props = defineProps<{ pending?: boolean; events?: boolean }>();
const { user } = useSpaces();
const tabs = {
  devices: "我的连接",
  pending: "待确认",
  rules: "写作规则",
  templates: "文档模板",
  events: "调用记录",
};
const requested = computed(() =>
  props.pending ? "pending" : props.events ? "events" : "devices",
);
const tab = ref<string>(requested.value);
const data = shallowRef<Overview>();
const count = ref(0);
const devices = useTemplateRef("devices");
const rules = useTemplateRef("rules");
const denied = ref("");
const loading = ref(false);
const delayed = ref(false);
const create = computed(
  () =>
    data.value?.policy.enabled &&
    data.value.connections.length &&
    data.value.connections.length < data.value.policy.maxConnections,
);
let request: AbortController | undefined;
let timer: number | undefined;
function cancel() {
  request?.abort();
  clearTimeout(timer);
}
async function load() {
  cancel();
  const { signal } = (request = new AbortController());
  loading.value = true;
  timer = window.setTimeout(() => (delayed.value = true), 200);
  if (tab.value !== "pending")
    void connectors
      .events("mine", { page: 1, pageSize: 10, pending: true }, signal)
      .then((r) => {
        if (!signal.aborted) count.value = r.total;
      })
      .catch(() => {
        if (!signal.aborted) count.value = 0;
      });
  try {
    const result = await connectors.load(signal);
    if (signal.aborted) return false;
    data.value = {
      ...result,
      locations: result.locations ?? [],
      templates: result.templates ?? [],
      connections: (result.connections ?? [])
        .filter((c) => c.status !== "revoked")
        .map((c) => ({ ...c, rules: c.rules ?? [], scopes: c.scopes ?? [] })),
    };
    denied.value = "";
    return true;
  } catch (e) {
    if (signal.aborted) return false;
    if (!transientFailure(e)) data.value = undefined;
    if (data.value && !denied.value) toast.error(message(e));
    denied.value = message(e);
    return false;
  } finally {
    if (!signal.aborted) {
      clearTimeout(timer);
      delayed.value = false;
      loading.value = false;
    }
  }
}
async function switchTab(next: string | number) {
  if (typeof next !== "string" || next === tab.value) return;
  if (rules.value && !(await rules.value.leave())) return;
  tab.value = next;
}
watch(requested, (to) => void switchTab(to));
watch(
  () => user.value.id,
  () => {
    data.value = undefined;
    count.value = 0;
    void load();
  },
);
onMounted(load);
onScopeDispose(cancel);
useEventListener(document, "visibilitychange", () => {
  if (!document.hidden && !loading.value) void load();
});
</script>
<template>
  <Tabs
    :model-value="tab"
    @update:model-value="switchTab"
    class="min-h-0 min-w-0 flex-1 gap-6 [@media(max-height:540px)]:gap-3"
  >
    <Teleport to="#connector-actions"
      ><Button
        v-if="tab === 'devices' && create"
        size="sm"
        :disabled="!!denied"
        @click="devices?.create()"
        ><Plus />新建连接</Button
      ></Teleport
    >
    <PageColumn class="shrink-0">
      <ScrollArea orientation="horizontal" class="max-w-full"
        ><TabsList aria-label="外部助手接入" class="w-full">
          <TabsTrigger v-for="(label, id) in tabs" :key="id" :value="id"
            >{{ label
            }}<Badge
              v-if="id === 'pending' && count"
              variant="secondary"
              class="tabular-nums"
              >{{ count }}</Badge
            ></TabsTrigger
          >
        </TabsList></ScrollArea
      >
    </PageColumn>
    <TabsContent
      v-for="id in ['pending', 'events']"
      :key="id"
      :value="id"
      class="flex min-h-0 min-w-0 flex-col"
      ><Operations
        :pending="id === 'pending'"
        @count="id === 'pending' && (count = $event)"
    /></TabsContent>
    <template v-if="tab !== 'pending' && tab !== 'events'">
      <LoadError
        v-if="denied && !data"
        :error="denied"
        :loading="loading"
        @retry="load"
      />
      <template v-else-if="data">
        <PageColumn v-if="denied"
          ><Button size="sm" variant="outline" :disabled="loading" @click="load"
            >刷新失败，重新加载</Button
          ></PageColumn
        >
        <TabsContent value="devices" class="flex min-h-0 flex-col"
          ><Devices
            ref="devices"
            :data="data"
            :stale="!!denied"
            @refresh="load"
        /></TabsContent>
        <TabsContent value="rules" class="flex min-h-0 flex-col"
          ><WritingRules
            ref="rules"
            :data="data"
            :stale="!!denied"
            @refresh="load"
        /></TabsContent>
        <TabsContent value="templates" class="flex min-h-0 flex-col"
          ><TemplateList :data="data" :stale="!!denied" @refresh="load"
        /></TabsContent>
      </template>
      <PageColumn v-else-if="delayed" class="grid gap-5"
        ><Skeleton v-for="n in 3" :key="n" class="h-16"
      /></PageColumn>
    </template>
  </Tabs>
</template>
