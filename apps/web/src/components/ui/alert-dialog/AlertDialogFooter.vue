<script setup lang="ts">
import type { HTMLAttributes } from "vue";
import { cn } from "cn";

const props = defineProps<{
  class?: HTMLAttributes["class"];
}>();
</script>

<template>
  <div
    data-slot="alert-dialog-footer"
    :class="
      cn(
        'flex flex-col-reverse flex-wrap justify-end gap-2 sm:flex-row landscape:flex-row',
        props.class,
      )
    "
  >
    <slot />
  </div>
</template>
