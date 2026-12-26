<script setup lang="ts">
import type { HTMLAttributes } from "vue";
import { PanelLeft } from "@lucide/vue";
import { cn } from "cn";
import { Button } from "@/components/ui/button";
import { useSidebar } from "./utils";

const props = defineProps<{
  class?: HTMLAttributes["class"];
}>();

const { toggleSidebar, isMobile, open, openMobile } = useSidebar();
</script>

<template>
  <Button
    data-sidebar="trigger"
    data-slot="sidebar-trigger"
    :aria-expanded="isMobile ? openMobile : open"
    type="button"
    title="切换侧栏"
    variant="ghost"
    size="icon"
    :class="cn('h-7 w-7', props.class)"
    @click="toggleSidebar"
  >
    <PanelLeft />
    <span class="sr-only">切换侧栏</span>
  </Button>
</template>
