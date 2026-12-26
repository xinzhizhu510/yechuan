<script setup lang="ts">
import { computed, nextTick, useTemplateRef, type HTMLAttributes } from "vue";
import { X } from "@lucide/vue";
import { cn } from "cn";
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import IconButton from "./IconButton.vue";

defineOptions({ inheritAttrs: false });
const props = defineProps<{
  modelValue: string | number | null;
  disabled?: boolean;
  required?: boolean;
  placeholder?: string;
  class?: HTMLAttributes["class"];
  clearable?: boolean;
}>();
const emit = defineEmits<{
  "update:modelValue": [value: string | number | null];
}>();
const trigger = useTemplateRef("trigger");
// 历史版本筛选和待核对文档的索引允许为 0，不能按真值判断。
const canClear = computed(
  () =>
    !!props.clearable &&
    !props.disabled &&
    props.modelValue !== null &&
    props.modelValue !== "",
);
function choose(value: unknown) {
  if (
    !props.disabled &&
    (typeof value === "string" || typeof value === "number")
  )
    emit("update:modelValue", value);
}
async function clear() {
  if (!canClear.value) return;
  emit("update:modelValue", null);
  await nextTick();
  trigger.value?.$el.focus({ preventScroll: true });
}
</script>
<template>
  <div :class="cn('relative min-w-0 max-w-full', props.class)">
    <Select
      :model-value="modelValue ?? ''"
      :disabled="disabled"
      :required="required"
      @update:model-value="choose"
    >
      <SelectTrigger
        ref="trigger"
        v-bind="$attrs"
        class="w-full min-w-0"
        :hide-icon="canClear"
      >
        <SelectValue :placeholder="placeholder ?? '请选择'" />
      </SelectTrigger>
      <SelectContent align="start" :collision-padding="8">
        <SelectGroup><slot /></SelectGroup>
      </SelectContent>
    </Select>
    <IconButton
      v-if="canClear"
      size="icon-xs"
      class="absolute top-1/2 right-2 -translate-y-1/2"
      :label="'清空' + ($attrs['aria-label'] ?? placeholder ?? '选择')"
      @click="clear"
      ><X
    /></IconButton>
  </div>
</template>
