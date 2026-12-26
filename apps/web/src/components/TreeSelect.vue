<script setup lang="ts">
import { computed } from "vue";
import { Check, ChevronsUpDown } from "@lucide/vue";
import { Button } from "@/components/ui/button";
import {
  Combobox,
  ComboboxAnchor,
  ComboboxTrigger,
  ComboboxList,
  ComboboxInput,
  ComboboxViewport,
  ComboboxEmpty,
  ComboboxGroup,
  ComboboxItem,
  ComboboxItemIndicator,
} from "@/components/ui/combobox";
defineOptions({ inheritAttrs: false });
type Option = { value: string; label: string };
const props = defineProps<{
  options: Option[];
  placeholder: string;
  disabled?: boolean;
}>();
const value = defineModel<string>({ required: true });
const selected = computed(() =>
  props.options.find((item) => item.value === value.value),
);
// 搜索文本只过滤已授权的选项。根目录可以是空字符串，不能用真值判断 ID。
function select(option: unknown) {
  const match = props.options.find(
    (o) => o.value === (option as Option | null)?.value,
  );
  if (match && !props.disabled) value.value = match.value;
}
</script>
<template>
  <Combobox
    :model-value="selected ?? null"
    by="value"
    :disabled="disabled"
    :reset-model-value-on-clear="false"
    @update:model-value="select"
  >
    <ComboboxAnchor as-child
      ><ComboboxTrigger
        as-child
        :aria-label="
          selected ? placeholder + '，' + selected.label : placeholder
        "
      >
        <Button
          v-bind="$attrs"
          type="button"
          variant="outline"
          class="w-full min-w-0 justify-between"
          :title="selected?.label"
          :disabled="disabled"
          ><span class="truncate">{{ selected?.label ?? placeholder }}</span
          ><ChevronsUpDown
        /></Button> </ComboboxTrigger
    ></ComboboxAnchor>
    <ComboboxList
      align="start"
      class="flex h-80 max-h-(--reka-combobox-content-available-height) w-(--reka-combobox-trigger-width) min-w-[min(16rem,calc(100vw-2rem))] max-w-[calc(100vw-2rem)] flex-col [&>[data-slot=command-input-wrapper]]:shrink-0"
    >
      <ComboboxInput
        placeholder="搜索名称或层级路径…"
        aria-label="搜索名称或层级路径"
      />
      <ComboboxViewport class="min-h-0 max-h-none flex-1 overscroll-contain p-1"
        ><ComboboxEmpty>没有匹配选项</ComboboxEmpty
        ><ComboboxGroup>
          <ComboboxItem
            v-for="item in options"
            :key="item.value"
            :value="item"
            :text-value="item.label"
          >
            <span class="min-w-0 flex-1 wrap-anywhere">{{
              item.label
            }}</span><ComboboxItemIndicator
              ><Check
            /></ComboboxItemIndicator> </ComboboxItem></ComboboxGroup
      ></ComboboxViewport>
    </ComboboxList>
  </Combobox>
</template>
