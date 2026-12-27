<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from "vue";
import { Button } from "@/components/ui/button";
import { SelectItem } from "@/components/ui/select";
import { Empty, EmptyDescription } from "@/components/ui/empty";
import AdminFormLayout from "@/components/AdminFormLayout.vue";
import OptionSelect from "@/components/OptionSelect.vue";
import FormError from "@/components/FormError.vue";
import { toast } from "@/lib/feedback";
import Preferences from "./Preferences.vue";
import Prompt from "./Prompt.vue";
import type { Connection, Overview } from "./types";
import { invalidRules } from "./routing";
import { useChange } from "./changes";
const props = defineProps<{ data: Overview; stale: boolean }>();
const emit = defineEmits<{ refresh: [] }>();
const active = computed(() =>
  props.data.connections.filter(
    (c) =>
      ["active", "pending"].includes(c.status) &&
      c.permissions.includes("create"),
  ),
);
const current = ref<Connection>();
const original = ref("");
const prompt = useTemplateRef("prompt");
const { busy, change, review } = useChange(() => emit("refresh"));
const dirty = computed(
  () => current.value && JSON.stringify(current.value) !== original.value,
);
const error = computed(() =>
  current.value ? invalidRules(props.data, current.value) : "",
);
function reset(c?: Connection) {
  original.value = c ? JSON.stringify(c) : "";
  current.value = c ? JSON.parse(original.value) : undefined;
  review.value = "";
}
watch(
  active,
  (items) => {
    const same = items.find((c) => c.id === current.value?.id);
    if (!same || !dirty.value) reset(same ?? items[0]);
    else if (same.version !== current.value?.version)
      review.value = "连接配置已变更。请先核对编辑内容，再重新加载。";
  },
  { immediate: true },
);
async function save() {
  if (
    !current.value ||
    error.value ||
    busy.value ||
    props.stale ||
    review.value
  )
    return false;
  let done = false;
  await change({ action: "update", connection: current.value }, (r) => {
    reset(r.connection || current.value);
    done = true;
    toast.success("写作规则已保存");
  });
  return done;
}
async function leave() {
  if (busy.value) return false;
  if (!dirty.value) return true;
  const decision = await prompt.value?.ask(
    "保存写作规则？",
    "切换后尚未保存的修改会丢失。",
    "保存并切换",
    false,
    "放弃修改",
  );
  return decision === "other" || (decision === "yes" && (await save()));
}
async function choose(id: string) {
  if (id === current.value?.id || !(await leave())) return;
  reset(active.value.find((c) => c.id === id));
}
defineExpose({ leave });
</script>
<template>
  <AdminFormLayout label="写作规则">
    <template v-if="current">
      <Teleport to="#connector-actions">
        <OptionSelect
          class="max-w-44"
          :disabled="busy"
          :model-value="current.id"
          aria-label="选择连接"
          @update:model-value="choose(String($event))"
          ><SelectItem v-for="c in active" :key="c.id" :value="c.id">{{
            c.name
          }}</SelectItem></OptionSelect
        >
      </Teleport>
      <Preferences :key="current.id" v-model="current" :data="data" test />
      <FormError kind="review" :message="review" />
      <FormError kind="validation" :message="error" />
      <div class="flex gap-2">
        <Button
          :disabled="!dirty || stale || busy || !!error || !!review"
          @click="save"
          >保存设置</Button
        >
        <Button
          variant="outline"
          :disabled="busy"
          @click="reset(active.find((c) => c.id === current?.id))"
          >{{ review ? "重新加载" : "取消" }}</Button
        >
      </div>
    </template>
    <Empty v-else
      ><EmptyDescription
        >请先创建一条允许写入草稿的连接。</EmptyDescription
      ></Empty
    >
  </AdminFormLayout>
  <Prompt ref="prompt" />
</template>
