<script setup lang="ts">
import { ChevronDown, ChevronRight, FileText, Folder } from "@lucide/vue";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import {
  SidebarMenu,
  SidebarMenuItem,
  SidebarMenuButton,
} from "@/components/ui/sidebar";
import type { Branch } from "./model";
defineProps<{ rows: Branch[] }>();
</script>
<template>
  <SidebarMenu>
    <SidebarMenuItem v-for="item in rows" :key="item.index">
      <Collapsible v-if="item.children.length" v-slot="{ open }" default-open>
        <CollapsibleTrigger as-child>
          <SidebarMenuButton
            type="button"
            :title="item.title"
            :aria-label="(open ? '收起' : '展开') + item.title"
          >
            <ChevronDown v-if="open" /><ChevronRight v-else />
            <Folder v-if="item.kind === 'folder'" /><FileText v-else />
            <span class="min-w-0 truncate">{{ item.title }}</span>
            <span
              class="ml-auto min-w-0 max-w-[45%] text-xs text-muted-foreground"
              :title="item.path"
              >{{ item.path }}</span
            >
          </SidebarMenuButton>
        </CollapsibleTrigger>
        <CollapsibleContent class="min-w-52 pl-5">
          <MigrationTree :rows="item.children" />
        </CollapsibleContent>
      </Collapsible>
      <div
        v-else
        class="flex min-w-52 items-center gap-2 py-1 pr-2 pl-8 text-sm"
      >
        <Folder
          v-if="item.kind === 'folder'"
          class="size-4 shrink-0"
        /><FileText v-else class="size-4 shrink-0" />
        <span class="min-w-0 wrap-anywhere">{{ item.title }}</span>
        <span
          v-if="item.path"
          class="ml-auto max-w-[45%] wrap-anywhere text-xs text-muted-foreground"
          >{{ item.path }}</span
        >
      </div>
    </SidebarMenuItem>
  </SidebarMenu>
</template>
