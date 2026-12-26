<script setup lang="ts">
import SearchTrigger from "@/search/SearchTrigger.vue";
import SmartFolders from "@/search/SmartFolders.vue";
import BrandMark from "@/components/BrandMark.vue";
import WorkspacePreferences from "@/components/WorkspacePreferences.vue";
import { computed } from "vue";
import {
  Archive,
  BookOpen,
  Database,
  Folder,
  Library,
  LogOut,
  Star,
  Sparkles,
  SlidersHorizontal,
  Trash2,
  Users,
} from "@lucide/vue";
import type { Book, User } from "@/api";
import SpaceSwitcher from "@/spaces/SpaceSwitcher.vue";
import AccountMenu from "@/spaces/AccountMenu.vue";
import { go, useSpaces } from "@/spaces/context";
import { Settings, ShieldCheck, Building2 } from "@lucide/vue";
import {
  Sidebar,
  SidebarHeader,
  SidebarContent,
  SidebarGroup,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuItem,
  SidebarMenuButton,
  SidebarMenuBadge,
  SidebarFooter,
  SidebarSeparator,
  SidebarTrigger,
  useSidebar,
} from "@/components/ui/sidebar";
import IconButton from "@/components/IconButton.vue";
const { current } = useSpaces();

const props = defineProps<{
  books: Book[];
  user: User;
  adminPage?: "users" | "storage";
  busy: boolean;
  stale: boolean;
  unavailable: boolean;
  view: string;
  group: string;
}>();
const emit = defineEmits<{
  select: [view: string, group?: string];
  users: [];
  storage: [];
  logout: [];
}>();
const { isMobile, setOpenMobile } = useSidebar();
const active = computed(() =>
  props.books.filter((b) => !b.deleted && !b.archived),
);
const groups = computed(() => {
  const counts = new Map<string, number>();
  for (const { group } of active.value) {
    if (group) counts.set(group, (counts.get(group) ?? 0) + 1);
  }
  return [...counts].sort(([a], [b]) => a.localeCompare(b, "zh"));
});
const menu = computed(() => [
  {
    value: "all",
    label: "全部文集",
    icon: Library,
    count: active.value.length,
  },
  {
    value: "owned",
    label: "我拥有的",
    icon: BookOpen,
    count: active.value.filter((b) => b.role === "owner").length,
  },
  {
    value: "starred",
    label: "我的收藏",
    icon: Star,
    count: active.value.filter((b) => b.starred).length,
  },
  {
    value: "archived",
    label: "已归档",
    icon: Archive,
    count: props.books.filter((b) => b.archived && !b.deleted).length,
  },
  {
    value: "deleted",
    label: "回收站",
    icon: Trash2,
    count: props.books.filter((b) => b.deleted).length,
  },
]);
function select(view: string, group = "") {
  setOpenMobile(false);
  emit("select", view, group);
}
</script>
<template>
  <Sidebar>
    <SidebarHeader class="gap-4 p-4">
      <div class="flex items-center gap-2">
        <BrandMark />
        <SidebarTrigger v-if="isMobile" class="ml-auto" aria-label="关闭侧栏" />
      </div>
      <SpaceSwitcher />
      <SearchTrigger :disabled="unavailable" />
    </SidebarHeader>
    <SidebarSeparator />
    <SidebarContent>
      <SidebarGroup role="navigation" aria-label="文集工作台">
        <SidebarGroupLabel>工作台</SidebarGroupLabel>
        <SidebarMenu>
          <SidebarMenuItem v-for="item in menu" :key="item.value">
            <SidebarMenuButton
              :is-active="!adminPage && view === item.value"
              :aria-current="
                !adminPage && view === item.value ? 'page' : undefined
              "
              @click="select(item.value)"
            >
              <component :is="item.icon" /><span>{{ item.label }}</span>
            </SidebarMenuButton>
            <SidebarMenuBadge v-if="!unavailable">{{
              item.count
            }}</SidebarMenuBadge>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarGroup>
      <SidebarGroup role="navigation" aria-label="空间管理">
        <SidebarMenu>
          <SidebarMenuItem
            ><SidebarMenuButton @click="go('#space')"
              ><Settings /><span>{{
                current.personal ? "个人空间设置" : "团队设置"
              }}</span></SidebarMenuButton
            ></SidebarMenuItem
          >
          <SidebarMenuItem v-if="current.role === 'owner'"
            ><SidebarMenuButton @click="go('#space/ai')"
              ><Sparkles /><span>AI 模型设置</span></SidebarMenuButton
            ></SidebarMenuItem
          >
          <SidebarMenuItem v-if="!current.personal"
            ><SidebarMenuButton @click="go('#space/members')"
              ><Users /><span>团队成员</span></SidebarMenuButton
            ></SidebarMenuItem
          >
          <SidebarMenuItem
            ><SidebarMenuButton @click="go('#teams')"
              ><Building2 /><span>我的团队</span></SidebarMenuButton
            ></SidebarMenuItem
          >
        </SidebarMenu>
      </SidebarGroup>
      <SidebarGroup v-if="user.admin" role="navigation" aria-label="系统管理">
        <SidebarGroupLabel>平台管理</SidebarGroupLabel>
        <SidebarMenu>
          <SidebarMenuItem
            ><SidebarMenuButton @click="go('#admin/settings')"
              ><ShieldCheck /><span>注册与平台设置</span></SidebarMenuButton
            ></SidebarMenuItem
          >
          <SidebarMenuItem
            ><SidebarMenuButton @click="go('#admin/spaces')"
              ><Building2 /><span>团队管理</span></SidebarMenuButton
            ></SidebarMenuItem
          >
          <SidebarMenuItem
            ><SidebarMenuButton @click="go('#admin/ai')"
              ><SlidersHorizontal /><span>AI 服务策略</span></SidebarMenuButton
            ></SidebarMenuItem
          >
          <SidebarMenuItem>
            <SidebarMenuButton
              id="users-entry"
              :is-active="adminPage === 'users'"
              :aria-current="adminPage === 'users' ? 'page' : undefined"
              @click="
                setOpenMobile(false);
                emit('users');
              "
              ><Users /><span>平台账号</span></SidebarMenuButton
            >
          </SidebarMenuItem>
          <SidebarMenuItem>
            <SidebarMenuButton
              id="storage-entry"
              :is-active="adminPage === 'storage'"
              :aria-current="adminPage === 'storage' ? 'page' : undefined"
              @click="
                setOpenMobile(false);
                emit('storage');
              "
              ><Database /><span>文件存储</span></SidebarMenuButton
            >
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarGroup>
      <template v-if="groups.length">
        <SidebarSeparator />
        <SidebarGroup role="navigation" aria-label="个人分组">
          <SidebarGroupLabel>个人分组</SidebarGroupLabel>
          <SidebarMenu>
            <SidebarMenuItem v-for="[label, count] in groups" :key="label">
              <SidebarMenuButton
                class="pr-10"
                :is-active="!adminPage && view === 'group' && label === group"
                :aria-current="
                  !adminPage && view === 'group' && label === group
                    ? 'page'
                    : undefined
                "
                @click="select('group', label)"
                ><Folder /><span :title="label">{{
                  label
                }}</span></SidebarMenuButton
              >
              <SidebarMenuBadge>{{ count }}</SidebarMenuBadge>
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarGroup>
      </template>
      <SmartFolders v-if="!unavailable" :books="books" :stale="stale" />
    </SidebarContent>
    <SidebarSeparator />
    <SidebarFooter class="min-w-0 flex-row items-center gap-2 p-3">
      <AccountMenu :busy="busy" />
      <WorkspacePreferences />
      <IconButton label="退出登录" :disabled="busy" @click="emit('logout')"
        ><LogOut
      /></IconButton>
    </SidebarFooter>
  </Sidebar>
</template>
