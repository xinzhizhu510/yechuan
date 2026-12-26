<script setup lang="ts">
import { Bookmark, History, Trash2, X, ArrowLeft } from "@lucide/vue";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarHeader,
  SidebarGroup,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuItem,
  SidebarMenuButton,
  SidebarMenuAction,
  SidebarTrigger,
  useSidebar,
} from "@/components/ui/sidebar";
import {
  Tooltip,
  TooltipTrigger,
  TooltipContent,
} from "@/components/ui/tooltip";
import WorkspacePreferences from "@/components/WorkspacePreferences.vue";
import BrandMark from "@/components/BrandMark.vue";
import SpaceSwitcher from "@/spaces/SpaceSwitcher.vue";
import SmartFolders from "./SmartFolders.vue";
import IconButton from "@/components/IconButton.vue";
import type { Book } from "@/api";
import { sameQuery, type Condition } from "./model";
defineProps<{
  saved: Condition[];
  recent: Condition[];
  books: Book[];
  query: Condition;
  stale?: boolean;
}>();
const emit = defineEmits<{
  apply: [value: Condition];
  refresh: [];
  clear: [];
  remove: [value: Condition];
  back: [];
}>();
const { setOpenMobile, isMobile } = useSidebar();
function submit(value: Condition) {
  setOpenMobile(false);
  emit("apply", value);
}
</script>
<template>
  <Sidebar>
    <SidebarHeader class="gap-4 p-4">
      <div class="flex items-center gap-2">
        <BrandMark /><SidebarTrigger
          v-if="isMobile"
          class="ml-auto"
          aria-label="关闭侧栏"
        />
      </div>
      <SpaceSwitcher />
      <SidebarMenu
        ><SidebarMenuItem
          ><SidebarMenuButton @click="emit('back')"
            ><ArrowLeft />返回工作区</SidebarMenuButton
          ></SidebarMenuItem
        ></SidebarMenu
      >
    </SidebarHeader>
    <SidebarContent>
      <SidebarGroup
        v-for="group in [
          { title: '已保存的搜索', items: saved, icon: Bookmark, stored: true },
          { title: '最近搜索', items: recent, icon: History, stored: false },
        ]"
        :key="group.title"
      >
        <div class="flex items-center">
          <SidebarGroupLabel class="flex-1">{{
            group.title
          }}</SidebarGroupLabel>
          <IconButton
            v-if="!group.stored && recent.length"
            label="清空最近搜索"
            @click="emit('clear')"
            ><Trash2
          /></IconButton>
        </div>
        <SidebarMenu v-if="group.items.length">
          <SidebarMenuItem
            v-for="item in group.items"
            :key="item.bookId + item.text"
          >
            <SidebarMenuButton
              :is-active="sameQuery(item, query)"
              :title="item.text"
              @click="submit(item)"
            >
              <component :is="group.icon" /><span
                >{{
                  item.bookId
                    ? books.find((b) => b.id === item.bookId)?.name + " / "
                    : ""
                }}{{ item.text }}</span
              >
            </SidebarMenuButton>
            <Tooltip v-if="group.stored"
              ><TooltipTrigger as-child
                ><SidebarMenuAction
                  aria-label="取消保存搜索"
                  @click="emit('remove', item)"
                  ><X /></SidebarMenuAction></TooltipTrigger
              ><TooltipContent>取消保存</TooltipContent></Tooltip
            >
          </SidebarMenuItem>
        </SidebarMenu>
        <p v-else class="px-2 py-1 text-sm text-muted-foreground">
          {{
            group.stored ? "保存条件后可在这里重复搜索。" : "还没有搜索记录。"
          }}
        </p>
      </SidebarGroup>
      <SmartFolders
        :books="books"
        :query="query"
        :stale="stale"
        @refresh="emit('refresh')"
        @apply="submit"
      />
    </SidebarContent>
    <SidebarFooter class="items-end p-3"
      ><WorkspacePreferences
    /></SidebarFooter>
  </Sidebar>
</template>
