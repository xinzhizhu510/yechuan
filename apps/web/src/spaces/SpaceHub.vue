<script setup lang="ts">
import { computed, watch } from "vue";
import {
  ArrowLeftRight,
  BookMarked,
  Building2,
  ClipboardCheck,
  History,
  LayoutDashboard,
  Mail,
  Plus,
  Settings,
  ShieldCheck,
  Sparkles,
  ChartNoAxesColumn,
  SlidersHorizontal,
  UserRound,
  UserRoundPlus,
  Users,
  Database,
  Plug,
} from "@lucide/vue";
import {
  Sidebar,
  SidebarContent,
  SidebarHeader,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupLabel,
  SidebarSeparator,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarTrigger,
} from "@/components/ui/sidebar";
import { Separator } from "@/components/ui/separator";
import { Button } from "@/components/ui/button";
import BrandMark from "@/components/BrandMark.vue";
import BrandFooter from "@/components/BrandFooter.vue";
import WorkspaceLayout from "@/components/WorkspaceLayout.vue";
import WorkspaceTrigger from "@/components/WorkspaceTrigger.vue";
import WorkspacePreferences from "@/components/WorkspacePreferences.vue";
import { defineAsyncPage } from "@/lib/asyncPage";
import { toast } from "@/lib/feedback";
import MotionRegion from "@/components/MotionRegion.vue";
import PageSkeleton from "@/components/PageSkeleton.vue";
import PageColumn from "@/components/PageColumn.vue";
import { message } from "@/api";
import SpaceSwitcher from "./SpaceSwitcher.vue";
import AccountMenu from "./AccountMenu.vue";
import { useSpaces, go } from "./context";
import { label } from "./model";
import { roleNames } from "./api";
const AccountCenter = defineAsyncPage(
  () => import("@/account/AccountCenter.vue"),
);
const Connectors = defineAsyncPage(() => import("@/connectors/Personal.vue"));
const AdminConnectors = defineAsyncPage(() => import("@/connectors/Admin.vue"));
const AssistantReview = defineAsyncPage(
  () => import("@/connectors/Review.vue"),
);
const PlatformSettings = defineAsyncPage(
  () => import("@/account/PlatformSettings.vue"),
);
const SpaceSettings = defineAsyncPage(() => import("./SpaceSettings.vue"));
const MyTeams = defineAsyncPage(() => import("./MyTeams.vue"));
const JoinTeam = defineAsyncPage(() => import("./JoinTeam.vue"));
const Invitations = defineAsyncPage(() => import("./Invitations.vue"));
const TeamMembers = defineAsyncPage(() => import("./TeamMembers.vue"));
const TeamAssets = defineAsyncPage(() => import("./TeamAssets.vue"));
const TeamAudit = defineAsyncPage(() => import("./TeamAudit.vue"));
const ManageSpaces = defineAsyncPage(() => import("./ManageSpaces.vue"));
const AiSettings = defineAsyncPage(() => import("@/ai/admin/AiSettings.vue"));
const AiUsage = defineAsyncPage(() => import("@/ai/admin/AiUsage.vue"));
const props = defineProps<{
  route: string;
  invite: string;
  adminPage?: "users" | "storage";
}>();
const emit = defineEmits<{ adminPage: [page: "users" | "storage"] }>();
function select(path: string) {
  if (path === "#admin/users") return emit("adminPage", "users");
  if (path === "#admin/storage") return emit("adminPage", "storage");
  go(path);
}
const {
  current: space,
  directory,
  user,
  updated,
  logout,
  refresh,
} = useSpaces();
const manager = computed(() => space.value.role !== "member");
const review = computed(
  () => /^#account\/review\/([a-f0-9]{32})$/.exec(props.route)?.[1],
);
const personalAssistants = computed(
  () =>
    !!review.value ||
    ["#account/connectors/pending", "#account/connectors/events"].includes(
      props.route,
    ),
);
const key = computed(() =>
  personalAssistants.value
    ? "#account/connectors"
    : props.route.startsWith("#invite/")
      ? "#teams/join"
      : props.route,
);
const active = computed(() =>
  props.adminPage ? "#admin/" + props.adminPage : key.value,
);
const groups = computed(() => [
  {
    label: "账号",
    items: [
      { id: "#account", title: "个人资料与账号安全", icon: UserRound },
      { id: "#account/connectors", title: "外部助手接入", icon: Plug },
      { id: "#teams", title: "我的团队", icon: Building2 },
      { id: "#teams/invites", title: "收到的邀请", icon: Mail },
      { id: "#teams/requests", title: "我的加入申请", icon: ClipboardCheck },
      ...(directory.value.canCreateTeam
        ? [{ id: "#teams/new", title: "创建团队", icon: Plus }]
        : []),
      { id: "#teams/join", title: "加入团队", icon: UserRoundPlus },
    ],
  },
  {
    label: space.value.personal ? "当前空间" : "当前团队",
    items: [
      {
        id: "#space",
        title: space.value.personal ? "个人空间设置" : "团队设置",
        icon: Settings,
      },
      ...(space.value.role === "owner"
        ? [{ id: "#space/ai", title: "AI 模型设置", icon: Sparkles }]
        : []),
      { id: "#space/ai-usage", title: "AI 用量", icon: ChartNoAxesColumn },
      ...(!space.value.personal && manager.value
        ? [{ id: "#space/connectors", title: "助手接入策略", icon: Plug }]
        : []),
      ...(space.value.personal
        ? []
        : [
            { id: "#space/members", title: "团队成员", icon: Users },
            ...(manager.value
              ? [
                  { id: "#space/invites", title: "邀请成员", icon: Mail },
                  {
                    id: "#space/requests",
                    title: "审批申请",
                    icon: ClipboardCheck,
                  },
                ]
              : []),
            {
              id: "#space/assets",
              title: manager.value ? "团队资产" : "我负责的文集",
              icon: BookMarked,
            },
            { id: "#space/transfers", title: "交接记录", icon: ArrowLeftRight },
            ...(manager.value
              ? [{ id: "#space/audit", title: "操作记录", icon: History }]
              : []),
          ]),
    ],
  },
  ...(user.value.admin
    ? [
        {
          label: "平台管理",
          items: [
            {
              id: "#admin/settings",
              title: "注册与平台设置",
              icon: ShieldCheck,
            },
            { id: "#admin/spaces", title: "团队管理", icon: Building2 },
            { id: "#admin/ai", title: "AI 服务策略", icon: SlidersHorizontal },
            { id: "#admin/connectors", title: "外部助手管理", icon: Plug },
            { id: "#admin/users", title: "平台账号", icon: Users },
            { id: "#admin/storage", title: "文件存储", icon: Database },
          ],
        },
      ]
    : []),
]);
// 页头、内容与异步占位共用同一份宽度选择，避免切换菜单时各自移动。
const column = computed(() => {
  if (review.value) return "wide";
  if (key.value === "#teams") return "cards";
  return [
    "#account",
    "#account/connectors",
    "#admin/connectors",
    "#space/connectors",
    "#teams/new",
    "#teams/join",
    "#space",
    "#space/ai",
    "#admin/ai",
    "#admin/settings",
  ].includes(key.value)
    ? "form"
    : "wide";
});
const page = computed(() =>
  groups.value
    .flatMap((group) => group.items)
    .find((item) => item.id === key.value),
);
watch(
  [page, active],
  ([value]) => {
    if (value && !props.adminPage) document.title = value.title + " · 页川";
  },
  { immediate: true },
);
function changed() {
  void refresh().catch((reason) => toast.error(message(reason)));
}
</script>
<template>
  <WorkspaceLayout :navigation-key="active">
    <template #sidebar>
      <Sidebar>
        <SidebarHeader class="gap-3 p-4">
          <div class="flex items-center gap-2">
            <BrandMark /><SidebarTrigger
              class="ml-auto md:hidden"
              aria-label="关闭侧栏"
            />
          </div>
          <SpaceSwitcher />
          <Button variant="outline" @click="go()"
            ><LayoutDashboard />返回文集工作台</Button
          >
        </SidebarHeader>
        <SidebarSeparator />
        <SidebarContent>
          <SidebarGroup
            v-for="group in groups"
            :key="group.label"
            role="navigation"
            :aria-label="group.label"
          >
            <SidebarGroupLabel>{{ group.label }}</SidebarGroupLabel>
            <SidebarMenu>
              <SidebarMenuItem v-for="item in group.items" :key="item.id">
                <SidebarMenuButton
                  :id="
                    item.id === '#admin/users'
                      ? 'users-entry'
                      : item.id === '#admin/storage'
                        ? 'storage-entry'
                        : undefined
                  "
                  :is-active="item.id === active"
                  :aria-current="item.id === active ? 'page' : undefined"
                  @click="select(item.id)"
                >
                  <component :is="item.icon" /><span>{{ item.title }}</span>
                </SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
          </SidebarGroup>
        </SidebarContent>
        <SidebarSeparator />
        <SidebarFooter class="min-w-0 flex-row items-center gap-2 p-3"
          ><AccountMenu /><WorkspacePreferences
        /></SidebarFooter>
      </Sidebar>
    </template>
    <header class="shrink-0 px-3 md:px-4">
      <PageColumn :size="column">
        <template #navigation>
          <WorkspaceTrigger id="hub-sidebar-toggle" label="切换管理菜单" />
        </template>
        <div class="flex h-14 min-w-0 items-center justify-between gap-3">
          <h1
            class="min-w-0 truncate text-lg font-semibold"
            :title="page?.title"
          >
            {{ review ? "核对助手请求" : (page?.title ?? "无法打开页面") }}
          </h1>
          <div
            v-if="key === '#account/connectors' && !review"
            id="connector-actions"
            class="flex min-w-0 items-center gap-2"
          />
          <Button
            v-if="review"
            variant="outline"
            size="sm"
            @click="go('#account/connectors/pending')"
            >返回待确认</Button
          >
          <div
            v-if="key.startsWith('#space')"
            class="flex min-w-0 max-w-[48%] items-center gap-2 text-sm text-muted-foreground"
          >
            <span class="truncate" :title="label(space)">{{
              label(space)
            }}</span>
            <span v-if="!space.personal" class="shrink-0">{{
              roleNames[space.role]
            }}</span>
          </div>
        </div>
      </PageColumn>
    </header>
    <Separator />
    <!-- 仅重建内容区，隔离表单与请求。等懒加载完成后再触发主体入场。 -->
    <Suspense :key="key">
      <MotionRegion
        class="flex min-h-0 min-w-0 flex-1 flex-col px-3 py-4 md:px-4 [@media(max-height:540px)]:py-2"
      >
        <!-- 表单在滚动视口内居中。宽列表的筛选、表格和分页共同占用一列。 -->
        <PageColumn
          :size="column === 'form' ? 'full' : column"
          class="flex min-h-0 flex-1 flex-col gap-3 [@media(max-height:540px)]:gap-2"
        >
          <div v-if="!page" class="m-auto grid gap-4">
            <p>页面不存在或你已无权访问。</p>
            <Button @click="go()">返回文集工作台</Button>
          </div>
          <AssistantReview v-else-if="review" :id="review" :key="review" />
          <Connectors
            v-else-if="key === '#account/connectors'"
            :pending="route.endsWith('/pending')"
            :events="route.endsWith('/events')"
          />
          <AdminConnectors
            v-else-if="key === '#admin/connectors' && user.admin"
            level="platform"
          />
          <AdminConnectors
            v-else-if="
              key === '#space/connectors' && manager && !space.personal
            "
            level="team"
          />
          <AccountCenter
            v-else-if="key === '#account'"
            :user="user"
            @changed="updated"
            @logout="logout()"
          />
          <PlatformSettings
            v-else-if="key === '#admin/settings' && user.admin"
            :user="user"
            @changed="changed"
          />
          <ManageSpaces v-else-if="key === '#admin/spaces' && user.admin" />
          <AiSettings v-else-if="key === '#admin/ai' && user.admin" platform />
          <AiSettings
            v-else-if="key === '#space/ai' && space.role === 'owner'"
          />
          <AiUsage v-else-if="key === '#space/ai-usage'" />
          <MyTeams v-else-if="key === '#teams'" />
          <JoinTeam
            v-else-if="key === '#teams/join'"
            :key="invite"
            :code="invite"
          />
          <SpaceSettings
            v-else-if="key === '#teams/new' || key === '#space'"
            :create="key === '#teams/new'"
          />
          <TeamMembers v-else-if="key === '#space/members'" />
          <TeamAssets
            v-else-if="key === '#space/assets' || key === '#space/transfers'"
            :transfers="key.endsWith('transfers')"
          />
          <TeamAudit v-else-if="key === '#space/audit'" />
          <Invitations
            v-else
            :outgoing="key.startsWith('#space/')"
            :requests="key.endsWith('requests')"
          />
        </PageColumn>
      </MotionRegion>
      <template #fallback>
        <div
          class="min-h-0 flex-1 overflow-hidden px-3 py-4 md:px-4 [@media(max-height:540px)]:py-2"
        >
          <PageColumn :size="column">
            <PageSkeleton class="max-w-none p-0" />
          </PageColumn>
        </div>
      </template>
    </Suspense>
    <Separator /><BrandFooter />
  </WorkspaceLayout>
</template>
