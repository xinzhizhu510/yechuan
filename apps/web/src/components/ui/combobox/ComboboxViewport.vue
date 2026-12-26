<script setup lang="ts">
import type { ComboboxViewportProps } from "reka-ui";
import type { HTMLAttributes } from "vue";
import { reactiveOmit } from "@vueuse/core";
import { cn } from "cn";
import { ComboboxViewport, useForwardProps } from "reka-ui";
import { ScrollArea } from "../scroll-area";

const props = defineProps<
  ComboboxViewportProps & { class?: HTMLAttributes["class"] }
>();

const delegatedProps = reactiveOmit(props, "class");

const forwarded = useForwardProps(delegatedProps);
</script>

<template>
  <ScrollArea
    fit-content
    :viewport-tabindex="-1"
    :class="
      cn(
        'max-h-[300px] [&>[data-slot=scroll-area-viewport]]:scroll-py-1',
        props.class,
      )
    "
  >
    <ComboboxViewport data-slot="combobox-viewport" v-bind="forwarded">
      <slot />
    </ComboboxViewport>
  </ScrollArea>
</template>
