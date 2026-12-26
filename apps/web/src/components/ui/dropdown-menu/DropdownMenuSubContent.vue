<script setup lang="ts">
import type {
  DropdownMenuSubContentEmits,
  DropdownMenuSubContentProps,
} from "reka-ui";
import type { HTMLAttributes } from "vue";
import { reactiveOmit } from "@vueuse/core";
import { cn } from "cn";
import { popupMotion } from "../motion";
import { ScrollArea } from "../scroll-area";
import { DropdownMenuSubContent, useForwardPropsEmits } from "reka-ui";

const props = defineProps<
  DropdownMenuSubContentProps & { class?: HTMLAttributes["class"] }
>();
const emits = defineEmits<DropdownMenuSubContentEmits>();

const delegatedProps = reactiveOmit(props, "class");

const forwarded = useForwardPropsEmits(delegatedProps, emits);
</script>

<template>
  <DropdownMenuSubContent
    data-slot="dropdown-menu-sub-content"
    v-bind="forwarded"
    :class="
      cn(
        popupMotion,
        'bg-popover text-popover-foreground z-50 flex max-h-(--reka-dropdown-menu-content-available-height) min-w-[8rem] max-w-(--reka-dropdown-menu-content-available-width) flex-col origin-(--reka-dropdown-menu-content-transform-origin) overflow-hidden rounded-md border shadow-lg',
        props.class,
      )
    "
  >
    <ScrollArea fit-content :viewport-tabindex="-1">
      <div class="p-1"><slot /></div>
    </ScrollArea>
  </DropdownMenuSubContent>
</template>
