<script setup lang="ts">
import { useTemplateRef, type HTMLAttributes } from "vue";
import { useVModel } from "@vueuse/core";
import { cn } from "cn";
import { ScrollAreaRoot } from "reka-ui";
import TextareaScrollBar from "./TextareaScrollBar.vue";

defineOptions({ inheritAttrs: false });

const props = defineProps<{
  class?: HTMLAttributes["class"];
  rootClass?: HTMLAttributes["class"];
  defaultValue?: string | number;
  modelValue?: string | number;
}>();

const emits = defineEmits<{
  (e: "update:modelValue", payload: string | number): void;
}>();

const modelValue = useVModel(props, "modelValue", emits, {
  passive: true,
  defaultValue: props.defaultValue,
});
const element = useTemplateRef("element");
defineExpose({ element });
</script>

<template>
  <ScrollAreaRoot
    data-slot="textarea-root"
    :class="cn('flex min-w-0 w-full flex-col', rootClass)"
  >
    <textarea
      ref="element"
      v-model="modelValue"
      data-slot="textarea"
      v-bind="$attrs"
      :class="
        cn(
          'border-input placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-ring/50 aria-invalid:ring-destructive/20 dark:aria-invalid:ring-destructive/40 aria-invalid:border-destructive dark:bg-input/30 flex field-sizing-content min-h-16 w-full rounded-md border bg-transparent px-3 py-2 text-base shadow-xs transition-[color,box-shadow] outline-none focus-visible:ring-3 disabled:cursor-not-allowed disabled:opacity-50 md:text-sm',
          'scrollbar-none [&::-webkit-scrollbar]:hidden',
          props.class,
        )
      "
    />
    <TextareaScrollBar :viewport="element" :value="modelValue" />
  </ScrollAreaRoot>
</template>
