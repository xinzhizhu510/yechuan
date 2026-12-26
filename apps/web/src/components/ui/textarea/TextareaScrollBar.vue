<script setup lang="ts">
import { onMounted, ref, useTemplateRef, watch } from "vue";
import { useResizeObserver } from "@vueuse/core";
import { injectScrollAreaRootContext } from "reka-ui";
import { ScrollBar } from "@/components/ui/scroll-area";

const props = defineProps<{
  viewport: HTMLTextAreaElement | null;
  value?: string | number;
}>();
const area = injectScrollAreaRootContext();
const content = useTemplateRef("content");
const height = ref(0);

// 文本框自身是唯一滚动视口，输入法、光标及选区仍由浏览器处理。
watch(() => props.viewport, area.onViewportChange, { immediate: true });
onMounted(() => area.onContentChange(content.value!));

// 固定高度时输入只改变 scrollHeight。给 Reka 一个可观测的尺寸节点，
// 无需复制正文或重新挂载文本框，换行、缩放与外部赋值都能更新滑块。
function measure() {
  height.value = props.viewport?.scrollHeight ?? 0;
}
watch(() => props.value, measure, { flush: "post" });
useResizeObserver(() => props.viewport, measure);
</script>
<template>
  <span
    aria-hidden="true"
    class="pointer-events-none invisible absolute inset-0 overflow-clip"
  >
    <span ref="content" class="block" :style="{ height: height + 'px' }" />
  </span>
  <ScrollBar @mousedown.prevent />
</template>
