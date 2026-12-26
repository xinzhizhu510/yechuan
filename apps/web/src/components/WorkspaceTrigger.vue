<script setup lang="ts">
import { SidebarTrigger, useSidebar } from "@/components/ui/sidebar";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import BrandMark from "./BrandMark.vue";

defineOptions({ inheritAttrs: false });
withDefaults(defineProps<{ label?: string }>(), { label: "切换侧栏" });
const { open, isMobile } = useSidebar();
</script>
<template>
  <BrandMark v-if="!isMobile && !open" compact class="inline-flex" />
  <Tooltip>
    <TooltipTrigger as-child>
      <SidebarTrigger v-bind="$attrs" :aria-label="label" :title="label" />
    </TooltipTrigger>
    <TooltipContent>{{ label }}</TooltipContent>
  </Tooltip>
</template>
