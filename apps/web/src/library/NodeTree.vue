<script lang="ts" setup>
import {
  ArrowDown,
  ArrowUp,
  ChevronDown,
  ChevronRight,
  Ellipsis,
  FilePlus,
  FolderPlus,
  Folder,
  FileText,
  Copy,
  FolderInput,
  History,
  Pencil,
  Star,
  Trash2,
  Undo2,
} from "@lucide/vue";
import {
  SidebarMenu,
  SidebarMenuItem,
  SidebarMenuButton,
  SidebarMenuAction,
} from "@/components/ui/sidebar";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuSeparator,
} from "@/components/ui/dropdown-menu";
import { Button } from "@/components/ui/button";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import type { Entry, Command } from "./model";
const props = defineProps<{
  groups: Map<string, Entry[]>;
  parent: string;
  active?: string;
  expanded: Set<string>;
  edit: boolean;
  manage: boolean;
  archived: boolean;
  canReadHistory: boolean;
  history: (item: Entry) => void;
  unavailable: boolean;
  choose: (item: Entry) => void;
  run: (cmd: Command, item: Entry) => void;
}>();
function toggle(id: string) {
  if (props.expanded.has(id)) props.expanded.delete(id);
  else props.expanded.add(id);
}
</script>
<template>
  <SidebarMenu>
    <Collapsible
      v-for="n in groups.get(parent)"
      :key="n.id"
      as-child
      :open="expanded.has(n.id)"
      @update:open="toggle(n.id)"
    >
      <SidebarMenuItem>
        <div class="flex min-w-0 items-center">
          <Tooltip v-if="groups.has(n.id)"
            ><TooltipTrigger as-child
              ><CollapsibleTrigger as-child>
                <Button
                  variant="ghost"
                  size="icon-xs"
                  :aria-label="(expanded.has(n.id) ? '折叠' : '展开') + n.title"
                  ><ChevronDown v-if="expanded.has(n.id)" /><ChevronRight
                    v-else
                /></Button> </CollapsibleTrigger></TooltipTrigger
            ><TooltipContent>{{
              expanded.has(n.id) ? "折叠" : "展开"
            }}</TooltipContent></Tooltip
          >
          <SidebarMenuButton
            :id="'tree-entry-' + n.id"
            :is-active="n.id === active"
            :disabled="n.deleted && (!manage || unavailable)"
            :aria-current="n.id === active ? 'page' : undefined"
            :class="{ 'ml-6': !groups.has(n.id) }"
            :title="n.title"
            @click="
              n.deleted
                ? run('restore', n)
                : n.kind === 'folder'
                  ? groups.has(n.id)
                    ? toggle(n.id)
                    : choose(n)
                  : choose(n)
            "
          >
            <Folder v-if="n.kind === 'folder'" /><FileText v-else />
            <Star v-if="n.starred" /><span>{{ n.title }}</span>
          </SidebarMenuButton>
          <DropdownMenu
            v-if="
              !archived || (canReadHistory && n.kind === 'folder' && !n.deleted)
            "
          >
            <Tooltip
              ><TooltipTrigger as-child
                ><DropdownMenuTrigger as-child :disabled="unavailable"
                  ><SidebarMenuAction
                    :aria-label="n.title + '的操作'"
                    :disabled="unavailable"
                    ><Ellipsis /></SidebarMenuAction></DropdownMenuTrigger></TooltipTrigger
              ><TooltipContent>更多操作</TooltipContent></Tooltip
            >
            <DropdownMenuContent align="start">
              <DropdownMenuGroup v-if="n.deleted">
                <DropdownMenuItem @select="run('restore', n)"
                  ><Undo2 />恢复</DropdownMenuItem
                >
              </DropdownMenuGroup>
              <template v-else>
                <DropdownMenuGroup>
                  <DropdownMenuItem v-if="!archived" @select="run('star', n)"
                    ><Star />{{
                      n.starred ? "取消收藏" : "收藏"
                    }}</DropdownMenuItem
                  >
                  <DropdownMenuItem
                    v-if="canReadHistory && n.kind === 'folder'"
                    @select="history(n)"
                  >
                    <History />目录名称历史
                  </DropdownMenuItem>
                </DropdownMenuGroup>
                <template v-if="edit">
                  <DropdownMenuSeparator />
                  <DropdownMenuGroup>
                    <DropdownMenuItem @select="run('doc', n)"
                      ><FilePlus />新建子文档</DropdownMenuItem
                    >
                    <DropdownMenuItem @select="run('folder', n)"
                      ><FolderPlus />新建子目录</DropdownMenuItem
                    >
                    <DropdownMenuItem @select="run('rename', n)"
                      ><Pencil />重命名</DropdownMenuItem
                    >
                    <DropdownMenuItem @select="run('move', n)"
                      ><FolderInput />移动到</DropdownMenuItem
                    >
                    <DropdownMenuItem @select="run('copy', n)"
                      ><Copy />复制到</DropdownMenuItem
                    >
                    <DropdownMenuItem @select="run('up', n)"
                      ><ArrowUp />上移</DropdownMenuItem
                    >
                    <DropdownMenuItem @select="run('down', n)"
                      ><ArrowDown />下移</DropdownMenuItem
                    >
                  </DropdownMenuGroup>
                </template>
                <template v-if="manage">
                  <DropdownMenuSeparator />
                  <DropdownMenuGroup
                    ><DropdownMenuItem
                      variant="destructive"
                      @select="run('delete', n)"
                      ><Trash2 />移入回收站</DropdownMenuItem
                    ></DropdownMenuGroup
                  >
                </template>
              </template>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
        <CollapsibleContent v-if="groups.has(n.id)" class="pl-3">
          <NodeTree v-bind="props" :parent="n.id" />
        </CollapsibleContent>
      </SidebarMenuItem>
    </Collapsible>
  </SidebarMenu>
</template>
