<script setup lang="ts">
import type { ListboxContentProps } from "reka-ui";
import type { HTMLAttributes } from "vue";
import { reactiveOmit } from "@vueuse/core";
import { cn } from "cn";
import { ListboxContent, useForwardProps } from "reka-ui";
import { ScrollArea } from "../scroll-area";

const props = defineProps<
  ListboxContentProps & { class?: HTMLAttributes["class"] }
>();

const delegatedProps = reactiveOmit(props, "class");

const forwarded = useForwardProps(delegatedProps);
</script>

<template>
  <ListboxContent
    data-slot="command-list"
    v-bind="forwarded"
    :class="
      cn('flex min-h-0 max-h-[300px] flex-col overflow-hidden', props.class)
    "
  >
    <ScrollArea
      fit-content
      :viewport-tabindex="-1"
      class="[&>[data-slot=scroll-area-viewport]]:scroll-py-1"
    >
      <div role="presentation">
        <slot />
      </div>
    </ScrollArea>
  </ListboxContent>
</template>
