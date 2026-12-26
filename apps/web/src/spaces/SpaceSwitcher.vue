<script setup lang="ts">
import { computed, ref } from "vue";
import {
  Building2,
  Check,
  ChevronsUpDown,
  Home,
  Mail,
  Plus,
  UserRoundPlus,
  Users,
  Settings,
  Pin,
} from "@lucide/vue";
import { Button } from "@/components/ui/button";
import {
  Command,
  CommandInput,
  CommandEmpty,
  CommandList,
  CommandGroup,
  CommandItem,
  CommandSeparator,
} from "@/components/ui/command";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import { Badge } from "@/components/ui/badge";
import { useSidebar } from "@/components/ui/sidebar";
import { useSpaces, go } from "./context";
import { roleNames } from "./api";
import { label } from "./model";
const { current, ordered, directory, switchTo } = useSpaces();
const { setOpenMobile } = useSidebar();
const open = ref(false);
const options = computed(() =>
  ordered.value.filter((s) => s.status === "active"),
);
function select(id: string) {
  open.value = false;
  setOpenMobile(false);
  if (id.startsWith("#")) go(id);
  else if (id !== current.value.id) void switchTo(id);
}
</script>
<template>
  <Popover v-model:open="open">
    <PopoverTrigger as-child>
      <Button
        variant="outline"
        class="w-full justify-start"
        :aria-label="'切换空间，当前为' + label(current)"
        :title="label(current)"
      >
        <Home v-if="current.personal" /><span v-else-if="current.icon">{{
          current.icon
        }}</span
        ><Building2 v-else />
        <span class="min-w-0 flex-1 truncate text-left">{{
          current.name
        }}</span>
        <Badge v-if="directory.pending" variant="secondary">{{
          directory.pending
        }}</Badge>
        <ChevronsUpDown />
      </Button>
    </PopoverTrigger>
    <PopoverContent
      align="start"
      class="h-[min(29rem,70dvh)] max-h-(--reka-popover-content-available-height) w-[min(21rem,calc(100vw-1.5rem))] p-0"
    >
      <Command class="[&>[data-slot=command-input-wrapper]]:shrink-0">
        <CommandInput
          placeholder="按空间名称或团队编号查找"
          aria-label="查找空间"
        />
        <CommandList class="min-h-0 max-h-none flex-1">
          <CommandEmpty>没有匹配的空间</CommandEmpty>
          <CommandGroup heading="切换空间">
            <CommandItem
              v-for="s in options"
              :key="s.id"
              :value="s.id"
              @select="select(s.id)"
            >
              <Home v-if="s.personal" /><Building2 v-else />
              <div class="min-w-0 flex-1">
                <div class="truncate">{{ s.name }}</div>
                <div class="text-xs text-muted-foreground" v-if="!s.personal">
                  {{ s.code }} · {{ roleNames[s.role] }}
                </div>
              </div>
              <Pin v-if="s.pinned" /><Check
                v-if="s.id === current.id"
                aria-label="当前空间"
              />
            </CommandItem>
          </CommandGroup>
          <CommandSeparator />
          <CommandGroup>
            <CommandItem value="settings" @select="select('#space')"
              ><Settings />{{
                current.personal ? "个人空间设置" : "团队设置"
              }}</CommandItem
            >
            <CommandItem value="teams" @select="select('#teams')"
              ><Users />我的团队</CommandItem
            >
            <CommandItem value="inbox" @select="select('#teams/invites')"
              ><Mail />收到的邀请</CommandItem
            >
            <CommandItem value="requests" @select="select('#teams/requests')"
              ><UserRoundPlus />我的加入申请</CommandItem
            >
          </CommandGroup>
          <CommandSeparator />
          <CommandGroup>
            <CommandItem
              v-if="directory.canCreateTeam"
              value="create"
              @select="select('#teams/new')"
              ><Plus />创建团队</CommandItem
            >
            <CommandItem value="join" @select="select('#teams/join')"
              ><UserRoundPlus />加入团队</CommandItem
            >
          </CommandGroup>
        </CommandList>
      </Command>
    </PopoverContent>
  </Popover>
</template>
