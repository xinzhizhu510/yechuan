<script setup lang="ts" generic="T extends string">
import { useId } from "vue";
import { Field, FieldLabel } from "@/components/ui/field";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@/components/ui/select";
const props = defineProps<{
  label: string;
  modelValue: T | "";
  values: readonly T[];
  names: Partial<Record<T, string>>;
  placeholder?: string;
}>();
const emit = defineEmits<{ "update:modelValue": [value: T] }>();
const id = useId();
function choose(value: unknown) {
  const key = props.values.find((v) => v === value);
  if (key) emit("update:modelValue", key);
}
</script>
<template>
  <Field>
    <FieldLabel :for="id">{{ label }}</FieldLabel>
    <Select :model-value="modelValue" @update:model-value="choose">
      <SelectTrigger :id="id" class="w-full"
        ><SelectValue :placeholder="placeholder ?? '请选择'"
      /></SelectTrigger>
      <SelectContent
        ><SelectItem v-for="v in values" :key="v" :value="v">{{
          names[v] ?? v
        }}</SelectItem></SelectContent
      >
    </Select>
    <slot />
  </Field>
</template>
