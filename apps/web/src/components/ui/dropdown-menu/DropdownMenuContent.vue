<script setup lang="ts">
import type {
  DropdownMenuContentEmits,
  DropdownMenuContentProps,
} from "reka-ui";
import type { HTMLAttributes } from "vue";
import { reactiveOmit } from "@vueuse/core";
import { cn } from "cn";
import { popupMotion } from "../motion";
import { ScrollArea } from "../scroll-area";
import {
  DropdownMenuContent,
  DropdownMenuPortal,
  useForwardPropsEmits,
} from "reka-ui";

defineOptions({
  inheritAttrs: false,
});

const props = withDefaults(
  defineProps<DropdownMenuContentProps & { class?: HTMLAttributes["class"] }>(),
  {
    sideOffset: 4,
  },
);
const emits = defineEmits<DropdownMenuContentEmits>();

const delegatedProps = reactiveOmit(props, "class");

const forwarded = useForwardPropsEmits(delegatedProps, emits);
</script>

<template>
  <DropdownMenuPortal>
    <DropdownMenuContent
      data-slot="dropdown-menu-content"
      v-bind="{ ...$attrs, ...forwarded }"
      :class="
        cn(
          popupMotion,
          'bg-popover text-popover-foreground z-50 flex max-h-(--reka-dropdown-menu-content-available-height) min-w-[8rem] max-w-(--reka-dropdown-menu-content-available-width) flex-col origin-(--reka-dropdown-menu-content-transform-origin) overflow-hidden rounded-md border shadow-md',
          props.class,
        )
      "
    >
      <ScrollArea fit-content :viewport-tabindex="-1">
        <div class="p-1"><slot /></div>
      </ScrollArea>
    </DropdownMenuContent>
  </DropdownMenuPortal>
</template>
