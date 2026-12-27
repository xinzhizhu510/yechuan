<script setup lang="ts">
import { computed, ref, useTemplateRef } from "vue";
import {
  Laptop,
  Ellipsis,
  Plus,
  Plug,
  Settings,
  Pause,
  Play,
  KeyRound,
  Unplug,
} from "@lucide/vue";
import AdminFormLayout from "@/components/AdminFormLayout.vue";
import FormError from "@/components/FormError.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { Button } from "@/components/ui/button";
import { Empty, EmptyDescription, EmptyTitle } from "@/components/ui/empty";
import { Separator } from "@/components/ui/separator";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
  SheetFooter,
} from "@/components/ui/sheet";
import { ScrollArea } from "@/components/ui/scroll-area";
import {
  DropdownMenu,
  DropdownMenuItem,
  DropdownMenuContent,
  DropdownMenuTrigger,
  DropdownMenuSeparator,
} from "@/components/ui/dropdown-menu";
import { FieldDescription } from "@/components/ui/field";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import { toast } from "@/lib/feedback";
import {
  permissions,
  type Overview,
  type Connection,
  type Target,
} from "./types";
import { badge, dateText, locate, locationName, expiring } from "./routing";
import { useChange } from "./changes";
import ConnectionWizard from "./ConnectionWizard.vue";
import Prompt from "./Prompt.vue";
const props = defineProps<{ data: Overview; stale: boolean }>();
const emit = defineEmits<{ refresh: [] }>();
const wizard = useTemplateRef("wizard");
const confirm = useTemplateRef("confirm");
const selected = ref("");
const open = ref(false);
const current = computed(() =>
  props.data.connections.find((c) => c.id === selected.value),
);
const { change, busy, review } = useChange(() => emit("refresh"));
const locked = computed(() => busy.value || !!review.value || props.stale);
const blocked = computed(() => !props.data.policy.enabled);
function name(t: Target) {
  return locationName(locate(props.data, t));
}
function path(c: Connection) {
  return c.permissions.includes("create")
    ? name(c.destination)
    : "未授权创建草稿";
}
function manage(c: Connection) {
  selected.value = c.id;
  open.value = true;
}
function create() {
  wizard.value?.start();
}
function edit(c: Connection) {
  open.value = false;
  wizard.value?.start(c);
}
function guide(c: Connection, token = "") {
  open.value = false;
  wizard.value?.verify(c, token);
}
const descriptions = {
  pause: [
    "停用连接",
    "暂停所有调用并取消待确认请求。恢复后需要重新发起未完成的请求。",
  ],
  resume: [
    "恢复连接",
    "使用原令牌恢复此设备的有效授权，已取消的请求不会恢复。",
  ],
  rotate: [
    "重置令牌",
    "旧令牌会立即失效，其他使用该令牌的设备也会中断。请及时更新 Codex 配置。",
  ],
  revoke: [
    "撤销连接",
    "所有授权和待确认请求将失效，此操作无法撤销。已保存的文章和调用记录会保留。",
  ],
};
async function execute(
  connection: Connection,
  action: keyof typeof descriptions,
) {
  if (locked.value) return;
  const [verb, info] = descriptions[action];
  const days = Math.min(90, props.data.policy.maxDays);
  if (
    (await confirm.value?.ask(
      verb + " · " + connection.name + "？",
      info + (action === "rotate" ? "新令牌有效期 " + days + " 天。" : ""),
      verb,
      action !== "resume",
    )) !== "yes"
  )
    return;
  open.value = false;
  void change(
    { action, connection, days: action === "rotate" ? days : undefined },
    (r) => {
      if (action === "rotate" && r.connection && r.token)
        guide(r.connection, r.token);
      else toast.success(verb + "成功");
    },
  );
}
defineExpose({ create });
</script>
<template>
  <AdminFormLayout label="我的连接">
    <div class="grid gap-2">
      <h2 class="font-medium">我的连接</h2>
      <FieldDescription v-if="blocked && data.policy.openApi"
        >平台仅启用了开放 API。请联系平台管理员启用 MCP 后再创建或调整 Codex
        连接。</FieldDescription
      >
      <FieldDescription v-else-if="blocked"
        >平台暂未开放外部助手接入。</FieldDescription
      >
      <FieldDescription
        v-else-if="data.connections.length >= data.policy.maxConnections"
        >已达到连接数量上限。撤销不再使用的连接后可以继续添加。</FieldDescription
      >
      <FieldDescription v-else
        >每台设备可单独设置访问范围和写入权限。</FieldDescription
      >
    </div>
    <div v-if="review" class="grid justify-items-start gap-2">
      <FormError kind="review" :message="review" /><Button
        variant="outline"
        size="sm"
        @click="
          review = '';
          emit('refresh');
        "
        >重新核对连接</Button
      >
    </div>
    <Empty v-if="!data.connections.length && !blocked">
      <Plug /><EmptyTitle>让 Codex 把排查过程整理成文章</EmptyTitle>
      <EmptyDescription
        >试着对 Codex 说「帮我把刚才的问题记到页川」。</EmptyDescription
      >
      <Button :disabled="locked" @click="create"><Plus />连接 Codex</Button>
      <Collapsible
        ><CollapsibleTrigger as-child
          ><Button variant="link">了解授权范围</Button></CollapsibleTrigger
        >
        <CollapsibleContent
          ><FieldDescription
            >只开放你勾选的文集、目录和操作。新增文章默认保存为草稿，覆盖原文和发布需要单独确认。</FieldDescription
          ></CollapsibleContent
        ></Collapsible
      >
    </Empty>
    <template v-for="(c, i) in data.connections" :key="c.id">
      <Separator v-if="i" />
      <section class="flex min-w-0 items-start gap-3">
        <Laptop class="mt-1 size-5 shrink-0" />
        <div
          class="flex min-w-0 flex-1 flex-col items-start justify-between gap-3 sm:flex-row sm:items-center"
        >
          <div class="grid min-w-0 flex-1 gap-1">
            <div class="flex flex-wrap items-center gap-2">
              <Button
                variant="ghost"
                class="h-auto max-w-full justify-start p-0 text-base font-semibold"
                @click="manage(c)"
                ><span class="truncate">{{ c.name }}</span></Button
              >
              <StatusBadge :tone="badge(data, c).tone">{{
                badge(data, c).text
              }}</StatusBadge>
              <StatusBadge v-if="expiring(c)" tone="warning">{{
                expiring(c)
              }}</StatusBadge>
            </div>
            <p class="truncate text-sm" :title="path(c)">
              {{ path(c)
              }}{{
                c.scopes.length > 1
                  ? " · 共 " + c.scopes.length + " 个授权位置"
                  : ""
              }}
            </p>
            <FieldDescription
              >{{
                c.status === "pending"
                  ? "尚未收到客户端验证请求"
                  : c.status === "paused"
                    ? "已停止所有调用"
                    : "最近调用 " + dateText(c.lastUsedAt)
              }}
              ·
              {{
                c.permissions.map((k) => permissions[k]).join("、")
              }}</FieldDescription
            >
          </div>
          <div class="flex items-center gap-1">
            <Button
              v-if="c.status === 'pending' && !blocked"
              size="sm"
              variant="outline"
              :disabled="locked"
              @click="guide(c)"
              >继续接入</Button
            >
            <Button
              v-else-if="c.status === 'expired' && !blocked"
              size="sm"
              variant="outline"
              :disabled="locked"
              @click="execute(c, 'rotate')"
              >重新授权</Button
            >
            <Button v-else size="sm" variant="outline" @click="manage(c)">{{
              badge(data, c).tone === "warning" ? "查看影响" : "管理"
            }}</Button>
            <DropdownMenu
              ><DropdownMenuTrigger as-child
                ><Button
                  size="icon-sm"
                  variant="ghost"
                  :disabled="locked"
                  :aria-label="'更多操作 · ' + c.name"
                  ><Ellipsis /></Button
              ></DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem @select="manage(c)"
                  ><Settings />连接详情</DropdownMenuItem
                >
                <DropdownMenuItem
                  v-if="!blocked && c.status !== 'expired'"
                  @select="edit(c)"
                  >编辑授权</DropdownMenuItem
                >
                <DropdownMenuItem
                  v-if="!blocked && c.status !== 'paused'"
                  @select="execute(c, 'rotate')"
                  ><KeyRound />重置令牌</DropdownMenuItem
                >
                <DropdownMenuItem
                  v-if="!blocked && c.status === 'paused'"
                  @select="execute(c, 'resume')"
                  ><Play />恢复连接</DropdownMenuItem
                >
                <DropdownMenuItem
                  v-else-if="['active', 'pending'].includes(c.status)"
                  @select="execute(c, 'pause')"
                  ><Pause />停用连接</DropdownMenuItem
                >
                <DropdownMenuSeparator /><DropdownMenuItem
                  variant="destructive"
                  @select="execute(c, 'revoke')"
                  ><Unplug />撤销连接</DropdownMenuItem
                >
              </DropdownMenuContent></DropdownMenu
            >
          </div>
        </div>
      </section>
    </template>
  </AdminFormLayout>
  <Sheet :open="open && !!current" @update:open="open = $event"
    ><SheetContent class="max-sm:w-full">
      <template v-if="current">
        <SheetHeader class="pr-10"
          ><SheetTitle class="wrap-anywhere">{{ current.name }}</SheetTitle
          ><SheetDescription
            >Codex · {{ badge(data, current).text }}</SheetDescription
          ></SheetHeader
        >
        <ScrollArea class="min-h-0 flex-1 px-4"
          ><div class="grid gap-5 wrap-anywhere text-sm">
            <section>
              <h3 class="font-medium">默认写入位置</h3>
              {{ path(current) }}
            </section>
            <section>
              <h3 class="font-medium">授权范围</h3>
              <p v-for="s in current.scopes" :key="s.bookId + s.parentId">
                {{ name(s) }}
              </p>
            </section>
            <section>
              <h3 class="font-medium">允许的操作</h3>
              {{ current.permissions.map((k) => permissions[k]).join("、") }}
            </section>
            <section>
              <h3 class="font-medium">项目映射</h3>
              <p v-if="!current.rules.length">未绑定项目</p>
              <p v-for="r in current.rules" :key="r.project">
                {{ r.project }} → {{ name(r.target) }}
              </p>
            </section>
            <section>
              <p>到期时间　{{ dateText(current.expiresAt) }}</p>
              <p>最近调用　{{ dateText(current.lastUsedAt) }}</p>
            </section>
            <div class="flex flex-wrap gap-2" v-if="!blocked">
              <Button
                size="sm"
                v-if="current.status !== 'expired'"
                :disabled="locked"
                @click="edit(current)"
                >编辑授权</Button
              >
              <Button
                size="sm"
                variant="outline"
                v-if="['pending', 'active'].includes(current.status)"
                :disabled="locked"
                @click="guide(current)"
                >接入指南</Button
              >
              <Button
                size="sm"
                variant="outline"
                v-if="current.status !== 'paused'"
                :disabled="locked"
                @click="execute(current, 'rotate')"
                >重置令牌</Button
              >
              <Button
                size="sm"
                variant="outline"
                v-if="current.status !== 'expired'"
                :disabled="locked"
                @click="
                  execute(
                    current,
                    current.status === 'paused' ? 'resume' : 'pause',
                  )
                "
                >{{
                  current.status === "paused" ? "恢复连接" : "停用连接"
                }}</Button
              >
            </div>
          </div></ScrollArea
        >
        <SheetFooter
          ><Button
            variant="destructive"
            :disabled="locked"
            @click="execute(current, 'revoke')"
            >撤销连接</Button
          ></SheetFooter
        >
      </template></SheetContent
    ></Sheet
  >
  <Prompt ref="confirm" />
  <ConnectionWizard
    ref="wizard"
    :data="data"
    :stale="stale"
    @refresh="emit('refresh')"
  />
</template>
