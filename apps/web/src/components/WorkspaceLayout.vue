<script setup lang="ts">
import { SidebarInset, SidebarProvider } from "@/components/ui/sidebar";
import { useWorkspacePreferences } from "@/composables/useWorkspacePreferences";
defineProps<{ navigationKey?: string }>();
const { sidebar, sidebarWidth } = useWorkspacePreferences();
</script>

<template>
  <!-- 整个工作区只占一屏，导航和内容各自决定滚动范围。弹层不参与主栏高度分配。 -->
  <SidebarProvider
    v-model:open="sidebar"
    :navigation-key="navigationKey"
    :width="sidebarWidth"
    class="h-dvh min-h-0 overflow-hidden"
  >
    <slot name="sidebar" />
    <SidebarInset class="min-h-0 min-w-0 overflow-hidden">
      <slot />
    </SidebarInset>
    <slot name="dialogs" />
  </SidebarProvider>
</template>
