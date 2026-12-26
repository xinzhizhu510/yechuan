<script setup lang="ts">
import type { ScrollAreaRootProps } from "reka-ui";
import { computed, useTemplateRef, type HTMLAttributes } from "vue";

import { reactiveOmit } from "@vueuse/core";
import { cn } from "cn";
import { ScrollAreaCorner, ScrollAreaRoot, ScrollAreaViewport } from "reka-ui";
import ScrollBar from "./ScrollBar.vue";

const props = defineProps<
  ScrollAreaRootProps & {
    class?: HTMLAttributes["class"];
    viewportLabel?: string;
    orientation?: "vertical" | "horizontal" | "both";
    viewportTabindex?: number;
    fitContent?: boolean;
  }
>();

const emit = defineEmits<{ viewportScroll: [event: Event] }>();
const delegatedProps = reactiveOmit(
  props,
  "class",
  "viewportLabel",
  "orientation",
  "viewportTabindex",
  "fitContent",
);

// Reka 的视口负责滚动，根节点仅负责布局。定位和双栏同步都应读写同一个视口。
const view = useTemplateRef<InstanceType<typeof ScrollAreaViewport>>("view");
const viewport = computed<HTMLElement | undefined>(
  () => view.value?.viewportElement,
);
function onScroll(event: Event) {
  emit("viewportScroll", event);
}
defineExpose({ viewport });
</script>

<template>
  <ScrollAreaRoot
    data-slot="scroll-area"
    v-bind="delegatedProps"
    :class="
      cn(
        'relative',
        fitContent && 'flex min-h-0 min-w-0 flex-col overflow-hidden',
        props.class,
      )
    "
  >
    <ScrollAreaViewport
      ref="view"
      data-slot="scroll-area-viewport"
      :role="viewportLabel ? 'region' : undefined"
      :aria-label="viewportLabel"
      :tabindex="viewportTabindex ?? 0"
      @scroll.passive="onScroll"
      :class="
        cn(
          'focus-visible:ring-ring/50 w-full rounded-[inherit] transition-[color,box-shadow] outline-none focus-visible:ring-3 focus-visible:outline-1',
          fitContent ? 'min-h-0 flex-auto overscroll-contain' : 'h-full',
          orientation === 'horizontal' && 'overscroll-x-contain',
        )
      "
    >
      <slot />
    </ScrollAreaViewport>
    <ScrollBar v-if="orientation !== 'horizontal'" />
    <ScrollBar
      v-if="orientation === 'horizontal' || orientation === 'both'"
      orientation="horizontal"
    />
    <ScrollAreaCorner />
  </ScrollAreaRoot>
</template>
