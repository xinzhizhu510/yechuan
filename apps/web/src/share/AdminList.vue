<script setup lang="ts">
import DialogBody from "@/components/DialogBody.vue";
import DialogLayout from "@/components/DialogLayout.vue";
import { useSpaces } from "@/spaces/context";
import { computed, onScopeDispose, ref, watch } from "vue";
import {
  ChartNoAxesColumn,
  Copy,
  Link2Off,
  Plus,
  RefreshCw,
  ExternalLink,
} from "@lucide/vue";
import { toast } from "@/lib/feedback";
import type { Book } from "@/api";
import IconButton from "@/components/IconButton.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { TableHead, TableCell } from "@/components/ui/table";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Badge } from "@/components/ui/badge";
import { Separator } from "@/components/ui/separator";
import {
  AlertDialog,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogCancel,
} from "@/components/ui/alert-dialog";
import AdminTable from "./AdminTable.vue";
import {
  type Share,
  type Visit,
  accessNames,
  states,
  shareApi,
  dateLabel,
  versionLabel,
  linkFor,
} from "./adminApi";
const { current: space } = useSpaces();

const props = defineProps<{
  book: Book;
  busy: boolean;
  created?: string;
  revision: number;
}>();
const emit = defineEmits<{
  create: [];
  revoke: [id: string];
  denied: [];
  refresh: [];
}>();
function openLink(token: string) {
  window.open(linkFor(token), "_blank", "noopener,noreferrer");
}
const details = defineModel<Share>("details");
const listFailed = ref(false);
const removing = ref<Share>();
const fallback = ref(props.created ?? "");
let copyRequest = 0;
onScopeDispose(() => copyRequest++);
watch([listFailed, () => props.busy, () => props.revision, details], () => {
  copyRequest++;
  if (listFailed.value || props.busy) removing.value = undefined;
});
const link = computed(() =>
  details.value
    ? details.value.status === "active"
      ? details.value.token
      : ""
    : fallback.value,
);
function loaded(items: Share[]) {
  copyRequest++;
  // 其他管理员可能已撤销链接，详情和手动复制框不能继续显示旧令牌。
  if (
    fallback.value &&
    !items.some(
      (item) => item.status === "active" && item.token === fallback.value,
    )
  )
    fallback.value = "";
  if (
    removing.value &&
    !items.some(
      (item) => item.id === removing.value?.id && item.status !== "revoked",
    )
  )
    removing.value = undefined;
  if (details.value)
    details.value = items.find((item) => item.id === details.value?.id);
}
async function copy(token: string) {
  if (!token || props.busy || listFailed.value) return;
  const request = ++copyRequest;
  try {
    await navigator.clipboard.writeText(linkFor(token));
    if (request !== copyRequest) return;
    toast.success("已复制分享链接");
  } catch {
    if (request !== copyRequest) return;
    fallback.value = token;
    toast.error("请在链接框中手动复制。");
  }
}
function revoke() {
  if (!removing.value || props.busy || listFailed.value) return;
  fallback.value = "";
  emit("revoke", removing.value.id);
  removing.value = undefined;
}
function see(item: Share) {
  fallback.value = "";
  details.value = item;
}
</script>
<template>
  <div v-if="!details" class="flex shrink-0 flex-wrap items-center gap-2">
    <span class="mr-auto text-sm text-muted-foreground">{{
      book.archived
        ? "文集已归档，可查看或撤销已有分享。"
        : !space.allowShare
          ? space.personal
            ? "个人外部分享已关闭，可在个人空间设置中开启。"
            : "当前团队未开放外链，仅支持分享给有阅读权限的成员。"
          : "已创建的分享链接"
    }}</span>
    <IconButton
      id="share-refresh"
      label="刷新分享列表"
      :disabled="busy"
      @click="
        fallback = '';
        emit('refresh');
      "
      ><RefreshCw
    /></IconButton>
    <Button
      v-if="
        !book.archived &&
        (space.allowShare || (!space.personal && book.visibility !== 'private'))
      "
      size="sm"
      :disabled="busy"
      @click="emit('create')"
      ><Plus />分享整本文集</Button
    >
  </div>
  <Button
    v-if="listFailed && details"
    variant="outline"
    :disabled="busy"
    @click="emit('refresh')"
    >重新加载分享列表</Button
  >
  <div
    v-else-if="link && !listFailed && !busy"
    class="flex shrink-0 items-center gap-2"
  >
    <Input
      readonly
      aria-label="分享链接"
      class="min-w-0 flex-1"
      :model-value="linkFor(link)"
      @focus="($event.target as HTMLInputElement).select()"
    />
    <Button size="sm" variant="outline" :disabled="busy" @click="copy(link)"
      ><Copy />复制链接</Button
    >
    <IconButton
      label="打开分享链接（计入访问次数）"
      :disabled="busy"
      @click="openLink(link)"
      ><ExternalLink
    /></IconButton>
  </div>
  <div
    v-show="!details"
    class="flex min-h-0 flex-1 flex-col gap-3 [@media(max-height:540px)]:gap-2"
  >
    <!-- @vue-generic {Share} -->
    <AdminTable
      :path="shareApi.path(book.id)"
      :revision="revision"
      :blocked="busy || !!removing"
      @failed="listFailed = $event"
      @loaded="loaded"
      empty-text="还没有分享链接"
      @denied="emit('denied')"
    >
      <template #header>
        <TableHead>分享内容</TableHead><TableHead>访问方式</TableHead
        ><TableHead>状态</TableHead><TableHead>访问次数</TableHead
        ><TableHead>到期时间</TableHead
        ><TableHead data-table-fixed="right" class="w-24">操作</TableHead>
      </template>
      <template #row="{ item, disabled }">
        <TableCell>
          <span
            class="block max-w-52 truncate font-medium"
            :title="item.title"
            >{{ item.title }}</span
          >
          <span class="text-xs text-muted-foreground"
            >{{ item.nodeId ? "文档" : "文集" }} ·
            {{ versionLabel(item) }}</span
          >
        </TableCell>
        <TableCell>{{ accessNames[item.mode] }}</TableCell>
        <TableCell
          ><StatusBadge :tone="states[item.status][1]">{{
            states[item.status][0]
          }}</StatusBadge></TableCell
        >
        <TableCell
          >{{ item.visits }} / {{ item.maxVisits || "不限" }}</TableCell
        >
        <TableCell>{{ dateLabel(item.expiresAt) }}</TableCell>
        <TableCell data-table-fixed="right">
          <IconButton
            label="复制分享链接"
            :disabled="disabled || !item.token || item.status !== 'active'"
            @click="copy(item.token)"
            ><Copy
          /></IconButton>
          <IconButton
            label="分享详情与访问记录"
            :disabled="disabled"
            @click="see(item)"
            ><ChartNoAxesColumn
          /></IconButton>
          <IconButton
            label="撤销分享"
            :disabled="disabled || item.status === 'revoked'"
            @click="removing = item"
            ><Link2Off
          /></IconButton>
        </TableCell>
      </template>
    </AdminTable>
  </div>
  <template v-if="details">
    <DialogBody class="max-h-[min(10rem,20dvh)] shrink-0"
      ><div class="grid gap-2 text-sm">
        <div class="flex flex-wrap items-center gap-2">
          <StatusBadge :tone="states[details.status][1]">{{
            states[details.status][0]
          }}</StatusBadge>
          <Badge variant="outline">{{ accessNames[details.mode] }}</Badge>
          <Badge variant="outline">{{ versionLabel(details) }}</Badge>
          <Badge v-if="details.allowCopy" variant="secondary">允许复制</Badge>
          <Badge v-if="details.allowDownload" variant="secondary"
            >下载附件</Badge
          >
          <Badge v-if="details.allowExport" variant="secondary"
            >导出 Markdown</Badge
          >
        </div>
        <p v-if="details.mode === 'members'" class="wrap-anywhere">
          指定成员 · {{ (details.memberNames ?? []).join("、") }}
        </p>
        <p class="wrap-anywhere text-muted-foreground">
          {{ details.creator }} 创建于 {{ dateLabel(details.createdAt) }} ·
          {{
            details.expiresAt
              ? "到期时间 " + dateLabel(details.expiresAt)
              : "长期有效"
          }}
          · 访问上限 {{ details.maxVisits || "不限" }}
        </p>
      </div></DialogBody
    >
    <Separator />
    <!-- @vue-generic {Visit} -->
    <AdminTable
      :path="shareApi.visitsPath(book.id, details.id)"
      :revision="revision"
      :blocked="busy"
      empty-text="还没有访问记录"
      @denied="emit('denied')"
    >
      <template #header
        ><TableHead>访问者</TableHead><TableHead>访问时间</TableHead></template
      >
      <template #row="{ item }"
        ><TableCell>{{ item.visitor || "匿名访客" }}</TableCell
        ><TableCell>{{ dateLabel(item.createdAt) }}</TableCell></template
      >
    </AdminTable>
  </template>
  <AlertDialog
    :open="!!removing"
    @update:open="!$event && (removing = undefined)"
  >
    <DialogLayout confirmation>
      <AlertDialogHeader>
        <AlertDialogTitle>撤销这条分享链接？</AlertDialogTitle>
      </AlertDialogHeader>
      <DialogBody
        ><AlertDialogDescription class="wrap-anywhere"
          >「{{
            removing?.title
          }}」的这条链接将立即失效，无法恢复。其他分享链接不受影响。</AlertDialogDescription
        ></DialogBody
      >
      <AlertDialogFooter
        ><AlertDialogCancel>取消</AlertDialogCancel
        ><Button
          variant="destructive"
          :disabled="busy || listFailed"
          @click="revoke"
          >确认撤销</Button
        ></AlertDialogFooter
      >
    </DialogLayout>
  </AlertDialog>
</template>
