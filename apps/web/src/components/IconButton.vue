<script setup lang="ts">
import { Button } from "@/components/ui/button";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
defineOptions({ inheritAttrs: false });
withDefaults(defineProps<{ label: string; size?: "icon-sm" | "icon-xs" }>(), {
  size: "icon-sm",
});
</script>
<template>
  <Tooltip>
    <TooltipTrigger as-child
      ><Button
        type="button"
        variant="ghost"
        :size="size"
        :aria-label="label"
        v-bind="$attrs"
        ><slot /></Button
    ></TooltipTrigger>
    <TooltipContent>{{ label }}</TooltipContent>
  </Tooltip>
</template>
