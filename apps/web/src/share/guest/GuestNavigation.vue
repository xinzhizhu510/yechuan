<script setup lang="ts">
import { computed } from "vue";
import { BookOpen, FileText, Folder } from "@lucide/vue";
import {
  Sidebar,
  SidebarHeader,
  SidebarContent,
  SidebarGroup,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarTrigger,
  useSidebar,
} from "@/components/ui/sidebar";
import BrandMark from "@/components/BrandMark.vue";
import { outline, type SharedTree } from "./model";

const props = defineProps<{ tree: SharedTree; selected: string }>();
const emit = defineEmits<{ select: [id: string] }>();
const rows = computed(() => outline(props.tree.items));
const { isMobile, setOpenMobile } = useSidebar();
function select(id: string) {
  setOpenMobile(false);
  emit("select", id);
}
</script>
<template>
  <Sidebar>
    <SidebarHeader class="flex-row items-center justify-between p-4">
      <BrandMark /><SidebarTrigger v-if="isMobile" aria-label="关闭分享目录" />
    </SidebarHeader>
    <SidebarContent>
      <SidebarGroup role="navigation" aria-label="分享文集">
        <SidebarGroupLabel class="gap-2"
          ><BookOpen /><span class="truncate" :title="tree.bookName">{{
            tree.bookName
          }}</span></SidebarGroupLabel
        >
        <SidebarMenu>
          <SidebarMenuItem
            v-for="{ item, depth } in rows"
            :key="item.id"
            :class="['', 'pl-3', 'pl-6', 'pl-9', 'pl-12'][Math.min(depth, 4)]"
          >
            <SidebarMenuButton
              v-if="item.kind === 'doc'"
              :is-active="item.id === selected"
              :aria-current="item.id === selected ? 'page' : undefined"
              :title="item.title"
              @click="select(item.id)"
              ><FileText /><span>{{ item.title }}</span></SidebarMenuButton
            >
            <SidebarGroupLabel v-else class="gap-2"
              ><Folder /><span class="truncate" :title="item.title">{{
                item.title
              }}</span></SidebarGroupLabel
            >
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarGroup>
    </SidebarContent>
  </Sidebar>
</template>
