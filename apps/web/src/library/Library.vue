<script setup lang="ts">
import DocumentTabs from "@/components/DocumentTabs.vue";
import {
  defineAsyncComponent,
  watch,
  computed,
  ref,
  shallowRef,
  onMounted,
  nextTick,
  useId,
} from "vue";
import { useRefresh } from "@/composables/useRefresh";
import { bookSession } from "@/spaces/memory";
import { createCommentDrafts, provideCommentDrafts } from "@/comments/drafts";
import { useOutlinePreference } from "@/composables/useWorkspacePreferences";
import { useFullscreen, useEventListener, useMediaQuery } from "@vueuse/core";
import {
  BookOpen,
  Columns2,
  ChevronDown,
  Maximize,
  Minimize,
  Zap,
  FilePlus,
  FolderPlus,
  ChevronLeft,
  ArrowLeft,
  Star,
  MoreHorizontal,
  Eye,
  PenLine,
  Save,
  History,
  CodeXml,
  FileDown,
  RefreshCw,
  Share2,
  Link2,
  Settings,
  Copy,
  Trash2,
} from "@lucide/vue";
import type { Book, User } from "@/api";
import { toast } from "@/lib/feedback";
import { vMotion } from "@/lib/motion";
import type { Jump as SearchJump } from "@/search/model";
import { render } from "@/workspace";
import { Button } from "@/components/ui/button";
import { ScrollArea } from "@/components/ui/scroll-area";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import StatusBadge from "@/components/StatusBadge.vue";
import WorkspaceLayout from "@/components/WorkspaceLayout.vue";
import DialogLayout from "@/components/DialogLayout.vue";
import DialogBody from "@/components/DialogBody.vue";
import LoadError from "@/components/LoadError.vue";
import { Tabs, TabsContent } from "@/components/ui/tabs";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuSeparator,
} from "@/components/ui/dropdown-menu";
import {
  Dialog,
  DialogTitle,
  DialogDescription,
  DialogHeader,
  DialogFooter,
} from "@/components/ui/dialog";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog";
import {
  Breadcrumb,
  BreadcrumbList,
  BreadcrumbItem,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "@/components/ui/breadcrumb";
import {
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import {
  Empty,
  EmptyTitle,
  EmptyHeader,
  EmptyDescription,
  EmptyContent,
  EmptyMedia,
} from "@/components/ui/empty";
import { Separator } from "@/components/ui/separator";
import { Skeleton } from "@/components/ui/skeleton";
import { Alert, AlertDescription } from "@/components/ui/alert";
import StatusBar from "@/components/StatusBar.vue";
import IconButton from "@/components/IconButton.vue";
import DocumentSurface from "@/components/DocumentSurface.vue";
import DocumentSidePanel from "@/components/DocumentSidePanel.vue";
import BookSettings from "@/team/BookSettings.vue";
import TreePanel from "./TreePanel.vue";
import NodeDialog from "./NodeDialog.vue";
import Revisions from "./Revisions.vue";
import { ancestors, status, type Entry, type Command } from "./model";
import type { NodeFields } from "./api";
import { useSpaces } from "@/spaces/context";
import { scopeFor } from "@/spaces/model";
import { useDocument } from "./useDocument";
import { defineAsyncPage } from "@/lib/asyncPage";
import { canManageShares, type ShareTarget } from "@/share/adminApi";

import { modes } from "@/editor/mode";
import { useTabPosition } from "@/editor/useTabPosition";
const { current: space } = useSpaces();
const CommentPanel = defineAsyncPage(
  () => import("@/comments/CommentPanel.vue"),
);
const ReferencePane = defineAsyncPage(() => import("./ReferencePane.vue"));
const MarkdownEditor = defineAsyncPage(
  () => import("@/editor/MarkdownEditor.vue"),
);
const ShareManager = defineAsyncComponent(
  () => import("@/share/ShareManager.vue"),
);
const sharing = ref(false),
  shareUsed = ref(false);
const shareTarget = shallowRef<ShareTarget>();
const { isFullscreen, isSupported, toggle } = useFullscreen();
const props = defineProps<{
  user: User;
  book: Book;
  initial?: string;
  jump?: SearchJump;
  catalogStale?: boolean;
  catalogLoading?: boolean;
}>();
const emit = defineEmits<{
  remember: [id: string, push?: boolean];
  refresh: [];
  jumped: [serial: number];
}>();
const edit = computed(
  () => props.book.role !== "reader" && !props.book.archived,
);
const manage = computed(
  () => edit.value && ["admin", "owner"].includes(props.book.role),
);
const {
  assistant,
  local,
  recovering,
  uploading,
  entries,
  current,
  failedRead,
  title,
  body,
  editing,
  dirty,
  problem,
  writeReview,
  saveError,
  titleError,
  refreshFailed,
  busy,
  saving,
  conflict,
  tabs,
  stale,
  nodes,
  read,
  revisionDenied,
  save,
  reload,
  reloadAfterWrite,
  resolve,
  execute,
  open,
  close,
  revalidate,
} = useDocument(
  props.book,
  scopeFor(props.user.id, space.value.id),
  (id, push) => emit("remember", id, push),
  () => emit("refresh"),
  () => !!props.catalogStale,
);
const memory = bookSession(scopeFor(props.user.id, space.value.id), props.book);
memory.comments ??= createCommentDrafts();
provideCommentDrafts(() => current.value?.id, memory.comments);
const settings = ref(false),
  zoom = ref(100);
const outline = useOutlinePreference();
const treePanel = ref<InstanceType<typeof TreePanel>>();
const reader = ref<InstanceType<typeof DocumentSurface>>();
const publishedHit = shallowRef<Pick<SearchJump, "line" | "version">>();
const tabBar = ref<InstanceType<typeof DocumentTabs>>();
const modal = shallowRef<{ cmd: Command; node?: Entry }>({ cmd: "doc" });
const nodeOpen = ref(false),
  versionOpen = ref(false);
// 目录只有名称版本，查看或恢复目录不应切换正在阅读的文档。
const historyFolder = shallowRef<Entry>();
const revisionTarget = computed(() => historyFolder.value ?? current.value);
watch(entries, (list) => {
  // 操作进行中失权时，连同旧目录一起移除弹窗中的文档信息。
  const target = modal.value.node;
  if (target && !list.some((entry) => entry.id === target.id)) {
    nodeOpen.value = false;
    modal.value = { cmd: "doc" };
  }
  const folder = historyFolder.value;
  if (
    folder &&
    !list.some((entry) => entry.id === folder.id && !entry.deleted)
  ) {
    versionOpen.value = false;
    historyFolder.value = undefined;
  }
});
watch(current, (doc) => {
  if (!doc && !historyFolder.value) versionOpen.value = false;
});
const revisions = ref<"history" | "review">();
const content = computed(() => render(body.value));
const path = computed(() =>
  current.value ? ancestors(current.value, entries.value) : [],
);
const saveFailed = computed(
  () => dirty.value && !!(saveError.value || problem.value || titleError.value),
);
const state = computed(() =>
  conflict.value
    ? "版本冲突"
    : uploading.value
      ? "文件上传中…"
      : saving.value
        ? "同步中…"
        : dirty.value
          ? saveFailed.value
            ? "保存失败"
            : local.value
              ? "本地已暂存"
              : "未保存"
          : current.value
            ? status(current.value)
            : "",
);
const properties = computed((): Record<string, string> => {
  const doc = current.value;
  if (!doc) return {};
  return {
    所属文集: props.book.name,
    所在目录: path.value.map((item) => item.title).join(" / ") || "根目录",
    文档标题: title.value,
    状态: state.value,
    已保存版本: "v" + doc.version,
    字数: String(content.value.words),
  };
});
const tone = computed(() => {
  if (props.book.archived) return "neutral";
  if (conflict.value || saveFailed.value) return "danger";
  if (saving.value || uploading.value || dirty.value) return "info";
  if (current.value?.pending || stale.value) return "warning";
  if (state.value === "已发布" || (editing.value && state.value === "草稿"))
    return "success";
  return "neutral";
});
const { position, mode } = useTabPosition(
  () => current.value?.id,
  () => tabs.value,
  memory.positions,
);
const wide = useMediaQuery("(min-width: 1120px)");
const comparisonTrigger = useId();
const comparisonOpen = ref(false);
const referenceId = ref("");
const canCompare = computed(
  () =>
    wide.value && !!current.value && (!editing.value || mode.value !== "split"),
);
const compare = computed(() => canCompare.value && comparisonOpen.value);
function toggleComparison() {
  if (
    !comparisonOpen.value &&
    (!referenceId.value || referenceId.value === current.value?.id)
  )
    referenceId.value =
      tabs.value.findLast((tab) => tab.id !== current.value?.id)?.id ?? "";
  comparisonOpen.value = !comparisonOpen.value;
}
async function closeComparison() {
  comparisonOpen.value = false;
  await nextTick();
  document.getElementById(comparisonTrigger)?.focus({ preventScroll: true });
}
const unavailable = computed(
  () =>
    !!props.catalogStale ||
    refreshFailed.value ||
    (!nodeOpen.value &&
      !versionOpen.value &&
      !current.value &&
      (busy.value || !!problem.value)),
);
const preview = computed(() => mode.value === "preview");
const discussion = computed(
  () =>
    current.value && {
      userId: props.user.id,
      book: props.book,
      doc: current.value,
      stale: unavailable.value || stale.value || !!conflict.value,
      dirty: dirty.value || saving.value || uploading.value,
    },
);
function recheckDiscussion() {
  // 讨论权限和文档版本分别复核，不替换编辑者尚未同步的正文。
  emit("refresh");
  void revalidate();
}
watch(titleError, (error) => {
  if (error && preview.value) mode.value = position.value.lastEdit;
});
watch(
  () => props.initial,
  async (id) => {
    if (
      props.jump ||
      !id ||
      !current.value ||
      current.value.id === id ||
      busy.value
    )
      return;
    const n = entries.value.find(
      (n) => n.id === id && !n.deleted && n.kind === "doc",
    );
    if (n) await choose(n);
    else {
      toast.error("引用的文档已移除或无权访问。");
      emit("remember", current.value.id);
    }
  },
);
const canPublish = computed(
  () =>
    edit.value &&
    !unavailable.value &&
    current.value &&
    !current.value.pending &&
    (dirty.value || current.value.version !== current.value.published),
);
function home() {
  location.hash = "";
}
function rememberFocus(focus = false) {
  tabBar.value?.reveal(focus);
}
function resumeReading() {
  if (!failedRead.value) return;
  failedRead.value = problem.value = "";
  rememberFocus(true);
}
async function choose(entry: Entry, focus = false) {
  if (entry.id === current.value?.id) {
    if (failedRead.value) return resumeReading();
    rememberFocus(focus);
    return;
  }
  if (await open(entry.id)) {
    await nextTick();
    rememberFocus(focus);
  } else if (current.value && props.initial === entry.id) {
    emit("remember", current.value.id);
  }
}
function selectTab(id: string | number) {
  const item = tabs.value.find((n) => n.id === id);
  if (item) void choose(item);
}
async function closeTab(id: string) {
  await close(id);
  await nextTick();
  rememberFocus(true);
}
async function leave() {
  return !busy.value && !uploading.value && !conflict.value && (await save());
}
defineExpose({
  leave,
  unsaved: () => dirty.value || saving.value || !!conflict.value,
});
async function refresh() {
  // 文集授权信息过期时仅重查文集，不触发正文保存或重放写操作。
  if (props.catalogStale) return emit("refresh");
  // 未保存的输入不能被重新加载覆盖，用户点击重试也不应重发此前失败的保存。
  if (dirty.value || saving.value) {
    await revalidate();
    return;
  }
  if (failedRead.value && problem.value && !refreshFailed.value) {
    if (await open(failedRead.value)) {
      await nextTick();
      rememberFocus(true);
    }
    return;
  }
  const target = current.value?.id ?? props.initial;
  const retry = !current.value && !!problem.value;
  const loaded = await execute(
    () => reload(target, editing.value),
    current.value ? "refresh" : undefined,
  );
  if (loaded && !retry) emit("refresh");
}
async function followSearch(hit: SearchJump) {
  try {
    if (hit.bookId !== props.book.id) return;
    // 搜索结果可能晚于撤权、删除或新版本。仅将 ID 用作定位提示，重新读取目录和正文。
    const documentHit = hit.kind === "doc";
    const loaded = await execute(() =>
      reload(documentHit ? hit.nodeId : current.value?.id, false, documentHit),
    );
    if (!loaded || props.jump?.serial !== hit.serial || conflict.value) return;
    await nextTick();
    if (hit.kind === "book") return;
    const entry = entries.value.find(
      (n) => n.id === hit.nodeId && n.kind === hit.kind && !n.deleted,
    );
    if (!entry) {
      if (current.value) toast.error("搜索结果已移除或无权访问，请重新搜索。");
      else problem.value = "搜索结果已移除或无权访问，请重新搜索。";
      return;
    }
    if (hit.kind === "folder") {
      await treePanel.value?.revealFolder(entry);
      return;
    }
    const doc = current.value;
    if (!doc || doc.id !== hit.nodeId) return;
    position.value.source = false;
    treePanel.value?.reveal(entry);
    rememberFocus();
    await nextTick();
    if (
      hit.source === "published" &&
      doc.published === hit.version &&
      doc.version !== hit.version &&
      props.book.role !== "reader"
    ) {
      // 已发布快照只在只读弹窗查看，不替换工作区的最新共享草稿。
      historyFolder.value = undefined;
      publishedHit.value = { version: hit.version, line: hit.line };
      revisions.value = "history";
      versionOpen.value = true;
    } else if (
      doc.version !== hit.version ||
      (hit.source === "published" && doc.published !== hit.version)
    ) {
      reader.value?.locate(0);
      toast.error("文档版本已变化，已打开当前可见版本。请重新搜索以定位。");
    } else {
      reader.value?.locate(hit.line);
    }
  } finally {
    emit("jumped", hit.serial);
  }
}
onMounted(() =>
  props.jump ? followSearch(props.jump) : execute(() => reload(props.initial)),
);
watch(
  () => props.jump?.serial,
  () => {
    if (props.jump) void followSearch(props.jump);
  },
);
async function poll() {
  if (
    !sharing.value &&
    !settings.value &&
    !nodeOpen.value &&
    !versionOpen.value &&
    !props.catalogStale &&
    (current.value || !problem.value) &&
    !conflict.value
  )
    return revalidate();
}
useRefresh(poll, 15000);
useEventListener(window, "keydown", (e) => {
  if (
    !e.defaultPrevented &&
    !e.isComposing &&
    e.keyCode !== 229 &&
    !e.shiftKey &&
    !e.altKey &&
    editing.value &&
    (e.ctrlKey || e.metaKey) &&
    e.key.toLowerCase() === "s"
  ) {
    e.preventDefault();
    // 评论输入框和弹层中的快捷键不能落到背后的文档上。
    if (
      e.target instanceof HTMLTextAreaElement ||
      document.querySelector('[role="dialog"],[role="alertdialog"]')
    )
      return;
    if (!busy.value && !conflict.value && !unavailable.value) void save();
  }
});
function dismiss() {
  nodeOpen.value = false;
  versionOpen.value = false;
  writeReview.value = "";
}
function checkWrite() {
  dismiss();
  void refresh();
}
async function run(cmd: Command, node?: Entry) {
  if (unavailable.value || !(await leave()) || unavailable.value) return;
  problem.value = "";
  writeReview.value = "";
  const target = node?.id === current.value?.id ? current.value : node;
  if (["star", "up", "down"].includes(cmd)) return mutate(cmd, target);
  modal.value = { cmd, node: target };
  nodeOpen.value = true;
}
function confirm(title: string, parentId: string) {
  if (nodeOpen.value)
    void mutate(modal.value.cmd, modal.value.node, title, parentId);
}
const completed: Record<Exclude<Command, "star" | "revert">, string> = {
  doc: "文档已创建",
  folder: "目录已创建",
  rename: "名称已更新",
  move: "已移动到目标位置",
  copy: "已复制到目标位置",
  up: "目录顺序已更新",
  down: "目录顺序已更新",
  delete: "已移入回收站",
  restore: "已从回收站恢复",
  publish: "文档已发布",
  submit: "已提交审核",
  withdraw: "文档已撤下",
  approve: "审核通过，送审版本已发布",
  reject: "已驳回本次审核",
};
async function mutate(
  cmd: Command,
  node?: Entry,
  name = "",
  parent = "",
  targetVersion?: number,
) {
  if (
    unavailable.value ||
    writeReview.value ||
    props.book.archived ||
    (cmd !== "star" && !edit.value) ||
    (["delete", "restore", "approve", "reject", "withdraw"].includes(cmd) &&
      !manage.value)
  )
    return;
  await execute(
    async () => {
      if (props.catalogStale || refreshFailed.value) return;
      const active = current.value?.id;
      const create = cmd === "doc" || cmd === "folder";
      let result: { id: string };
      if (create) {
        result = await nodes.create({
          parentId: node?.id ?? "",
          title: name,
          kind: cmd,
          body: "",
        });
      } else if (node) {
        const extra: NodeFields = {};
        if (cmd === "rename") {
          extra.title = name;
          extra.body = node.kind === "doc" ? (await read(node.id)).body : "";
        }
        if (cmd === "move" || cmd === "copy") extra.parentId = parent;
        if (cmd === "star") extra.starred = !node.starred;
        if (targetVersion) extra.targetVersion = targetVersion;
        result = await nodes.change(node.id, {
          action: cmd === "rename" ? "save" : cmd,
          version: node.version,
          ...extra,
        });
      } else return;
      dismiss();
      const selectNew =
        cmd === "doc" ||
        (["copy", "restore"].includes(cmd) && node?.kind === "doc");
      const removed =
        cmd === "delete" &&
        current.value &&
        [...path.value, current.value].some((n) => n.id === node?.id);
      const refreshed = await reloadAfterWrite(
        removed ? undefined : selectNew ? result.id : active,
        cmd === "doc" ||
          (cmd === "revert" && node?.kind === "doc") ||
          (!selectNew && !removed && editing.value),
      );
      if (!refreshed) return;
      if (cmd === "star")
        toast.success(
          node?.starred
            ? "已取消收藏"
            : node?.kind === "folder"
              ? "目录已收藏"
              : "文档已收藏",
        );
      else if (cmd === "revert") {
        if (node?.kind === "folder") toast.success("目录名称已恢复");
        else {
          position.value.source = false;
          mode.value = "live";
          toast.success("历史版本已恢复为草稿");
        }
      } else toast.success(completed[cmd]);
      const item = entries.value.find((n) => n.id === result.id);
      await nextTick();
      if (item && (create || ["move", "copy", "restore"].includes(cmd)))
        treePanel.value?.reveal(item);
      await nextTick();
      rememberFocus(false);
    },
    ["star", "up", "down"].includes(cmd) ? "action" : "dialog",
  );
}
async function historyDialog(mode: "history" | "review", folder?: Entry) {
  if (props.book.role === "reader" || folder?.deleted) return;
  if (!unavailable.value && (await leave()) && !unavailable.value) {
    problem.value = "";
    writeReview.value = "";
    historyFolder.value = folder;
    publishedHit.value = undefined;
    revisions.value = mode;
    versionOpen.value = true;
  }
}
async function showSettings() {
  if (!unavailable.value && (await leave()) && !unavailable.value)
    settings.value = true;
}
function share(doc?: Entry) {
  if (unavailable.value) return;
  void execute(async () => {
    // 最新草稿可能已改名。分享弹窗只显示当前发布版本的标题和版本号。
    if (doc) {
      const published = await read(doc.id, doc.published);
      if (!doc.published || published.published !== doc.published) {
        toast.error("发布版本已变化，请刷新后再分享。");
        return;
      }
      shareTarget.value = {
        id: doc.id,
        title: published.title,
        published: doc.published,
      };
    } else shareTarget.value = undefined;
    if (!props.catalogStale && !refreshFailed.value)
      shareUsed.value = sharing.value = true;
  }, "action");
}
function download() {
  if (!space.value.allowExport) return;
  const link = document.createElement("a");
  link.href = URL.createObjectURL(
    new Blob([body.value], { type: "text/markdown;charset=utf-8" }),
  );
  link.download = title.value + ".md";
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 1000);
}
function toggleEdit() {
  position.value.source = false;
  if (!editing.value) {
    editing.value = true;
    mode.value = "live";
  } else mode.value = preview.value ? position.value.lastEdit : "preview";
}
</script>
<template>
  <WorkspaceLayout>
    <template #sidebar>
      <TreePanel
        ref="treePanel"
        :entries="entries"
        :book="book"
        :user="user"
        :selected="current"
        :edit="edit"
        :manage="manage"
        :unavailable="unavailable"
        :pending="!current && (busy || !!problem)"
        @home="home"
        @settings="showSettings"
        @choose="choose"
        @history="historyDialog('history', $event)"
        @run="run"
      />
    </template>
    <Tabs
      :model-value="current?.id ?? ''"
      class="min-h-0 flex-1 gap-0"
      @update:model-value="selectTab"
    >
      <DocumentTabs
        ref="tabBar"
        :outline-available="
          !!current && !compare && (!editing || mode !== 'split')
        "
        :tabs="tabs"
        :fallback="book.name"
        @close="closeTab"
        ><div class="ml-auto flex items-center">
          <Button
            v-if="catalogStale || refreshFailed"
            variant="outline"
            size="sm"
            :aria-label="catalogStale ? '重新加载文集列表' : '重新加载文集'"
            :disabled="busy || saving || uploading"
            @click="refresh()"
            ><RefreshCw />重新加载</Button
          >
          <IconButton
            v-else
            label="刷新文集"
            :disabled="busy"
            @click="refresh()"
            ><RefreshCw
          /></IconButton>
          <IconButton
            v-if="canManageShares(book)"
            label="分享管理"
            :disabled="busy || uploading || unavailable"
            @click="share()"
            ><Link2
          /></IconButton>
          <IconButton
            v-if="wide && current"
            :id="comparisonTrigger"
            :label="compare ? '关闭文档对照' : '双文档对照'"
            :aria-pressed="compare"
            :disabled="!canCompare || (!compare && unavailable)"
            @click="toggleComparison"
            ><Columns2
          /></IconButton>
          <IconButton
            label="文集设置"
            :disabled="unavailable"
            @click="showSettings"
            ><Settings
          /></IconButton></div
      ></DocumentTabs>
      <Separator />
      <Alert
        v-if="
          current &&
          !failedRead &&
          (problem || stale) &&
          !nodeOpen &&
          !versionOpen &&
          !conflict
        "
        class="flex flex-wrap items-center gap-2"
      >
        <AlertDescription class="min-w-0 wrap-anywhere">{{
          problem || "有新的共享版本，刷新后可查看。"
        }}</AlertDescription>
        <Button size="sm" variant="outline" :disabled="busy" @click="refresh()"
          >重新加载</Button
        >
        <Button
          v-if="dirty && space.allowExport"
          size="sm"
          variant="ghost"
          @click="download"
          >下载本地修改</Button
        >
      </Alert>
      <LoadError
        v-if="current && failedRead && problem"
        title="暂时无法打开所选文档"
        :error="problem"
        :loading="busy"
        @retry="refresh"
      >
        <Button size="sm" variant="ghost" @click="resumeReading"
          >返回当前文档</Button
        >
      </LoadError>
      <TabsContent
        v-else-if="current"
        :key="current.id"
        :value="current.id"
        class="@container/doc flex min-h-0 flex-col"
      >
        <!-- 按文档栏宽度分行，标题与保存状态变化时操作组始终靠右。 -->
        <header
          class="grid shrink-0 grid-cols-[minmax(0,1fr)_auto] items-center gap-2 px-3 py-2 md:px-4 @[42rem]/doc:grid-cols-[minmax(0,1fr)_6rem_auto]"
        >
          <Breadcrumb class="min-w-0">
            <BreadcrumbList class="flex-nowrap">
              <BreadcrumbItem class="min-w-0"
                ><IconButton label="返回文集工作台" @click="home"
                  ><ArrowLeft /></IconButton
                ><span class="truncate">{{ book.name }}</span></BreadcrumbItem
              ><template v-if="path.length">
                <BreadcrumbSeparator class="max-md:hidden" />
                <BreadcrumbItem class="min-w-0 max-md:hidden"
                  ><span class="truncate">{{
                    path.map((n) => n.title).join(" / ")
                  }}</span></BreadcrumbItem
                >
              </template>
              <BreadcrumbSeparator />
              <BreadcrumbItem class="min-w-0"
                ><BreadcrumbPage class="truncate">{{
                  title
                }}</BreadcrumbPage></BreadcrumbItem
              >
            </BreadcrumbList>
          </Breadcrumb>
          <StatusBadge
            class="justify-self-end"
            :tone="tone"
            role="status"
            :title="saveError || undefined"
            >{{
              book.archived
                ? "已归档"
                : editing && !dirty && !saving && state === "草稿"
                  ? "草稿已保存"
                  : state
            }}</StatusBadge
          >
          <div
            class="col-span-2 flex min-w-0 items-center justify-end gap-1 @[42rem]/doc:col-span-1"
          >
            <IconButton
              v-if="
                manage &&
                current.published &&
                (space.allowShare ||
                  (!space.personal && book.visibility !== 'private'))
              "
              label="分享文档"
              :disabled="busy || uploading || unavailable"
              @click="share(current)"
              ><Share2
            /></IconButton>
            <IconButton
              v-if="!book.archived"
              :label="current.starred ? '取消收藏' : '收藏文档'"
              :aria-pressed="current.starred"
              :disabled="busy || uploading || unavailable"
              @click="run('star', current)"
              ><Star :fill="current.starred ? 'currentColor' : 'none'"
            /></IconButton>
            <template v-if="edit">
              <Button
                size="sm"
                variant="outline"
                :disabled="busy || (!editing && unavailable)"
                @click="toggleEdit"
                ><Eye v-if="editing && !preview" /><PenLine v-else /><span
                  class="@max-[24rem]/doc:sr-only"
                  >{{ editing && !preview ? "预览" : "编辑" }}</span
                ></Button
              >
              <Button
                size="sm"
                variant="secondary"
                :disabled="!editing || busy || saving || !dirty || unavailable"
                @click="save"
                ><Save class="@[24rem]/doc:hidden" /><span
                  class="@max-[24rem]/doc:sr-only"
                  >保存</span
                ></Button
              >
              <Button
                v-if="current.pending"
                :class="book.review ? 'min-w-24' : 'min-w-14'"
                size="sm"
                :disabled="busy || unavailable"
                @click="historyDialog('review')"
                >{{ manage ? "审核" : "查看送审版" }}</Button
              >
              <Button
                v-else
                size="sm"
                :class="book.review ? 'min-w-24' : 'min-w-14'"
                :disabled="busy || uploading || !canPublish"
                @click="run(book.review ? 'submit' : 'publish', current)"
                >{{ book.review ? "提交审核" : "发布" }}</Button
              >
            </template>
            <DropdownMenu>
              <Tooltip
                ><TooltipTrigger as-child>
                  <DropdownMenuTrigger as-child>
                    <Button
                      size="icon-sm"
                      variant="ghost"
                      aria-label="更多文档操作"
                      ><MoreHorizontal
                    /></Button>
                  </DropdownMenuTrigger> </TooltipTrigger
                ><TooltipContent>更多文档操作</TooltipContent></Tooltip
              >
              <DropdownMenuContent align="end">
                <DropdownMenuGroup>
                  <DropdownMenuItem
                    v-if="book.role !== 'reader'"
                    :disabled="unavailable"
                    @select="historyDialog('history')"
                    ><History />历史版本</DropdownMenuItem
                  >
                  <DropdownMenuItem
                    v-if="!editing"
                    @select="position.source = !position.source"
                    ><CodeXml />{{
                      position.source ? "阅读预览" : "查看源码"
                    }}</DropdownMenuItem
                  >
                  <DropdownMenuItem v-if="space.allowExport" @select="download"
                    ><FileDown />下载 Markdown</DropdownMenuItem
                  >
                  <DropdownMenuItem
                    v-if="edit"
                    :disabled="unavailable"
                    @select="run('doc', current)"
                    ><FilePlus />新建子文档</DropdownMenuItem
                  >
                  <DropdownMenuItem
                    v-if="edit"
                    :disabled="unavailable"
                    @select="run('copy', current)"
                    ><Copy />复制到</DropdownMenuItem
                  >
                </DropdownMenuGroup>
                <template v-if="manage">
                  <DropdownMenuSeparator />
                  <DropdownMenuGroup>
                    <DropdownMenuItem
                      v-if="current.published"
                      :disabled="unavailable"
                      @select="run('withdraw', current)"
                      >撤下发布版</DropdownMenuItem
                    >
                    <DropdownMenuItem
                      variant="destructive"
                      :disabled="unavailable"
                      @select="run('delete', current)"
                      ><Trash2 />移入回收站</DropdownMenuItem
                    >
                  </DropdownMenuGroup>
                </template>
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        </header>
        <Separator />
        <div class="@container flex min-h-0 flex-1">
          <div
            v-motion:document.change="editing"
            class="flex min-h-0 min-w-0 flex-1 flex-col"
          >
            <MarkdownEditor
              v-if="edit && editing"
              :key="current.id"
              v-model:title="title"
              v-model:body="body"
              v-model:mode="mode"
              :outline="outline && !compare"
              :properties="properties"
              v-model:uploading="uploading"
              :position="position"
              :title-error="titleError"
              :stale="unavailable"
              :assistant="assistant"
              :compare="compare"
              :remote-changed="stale"
              :blocked="!!conflict"
              @refresh="refresh"
              :book="book.id"
              :document-id="current.id"
              :entries="entries"
              :busy="busy || !!conflict"
              :content="content"
              :zoom="zoom"
            >
              <template #comments>
                <CommentPanel
                  v-if="discussion"
                  v-bind="discussion"
                  @invalidate="recheckDiscussion"
                />
              </template>
            </MarkdownEditor>
            <DocumentSurface
              v-else
              ref="reader"
              :title="title"
              :body="body"
              :content="content"
              :chapters="{
                currentId: current.id,
                items: entries,
                bookId: book.id,
              }"
              :zoom="zoom"
              :outline="outline && !compare"
              :properties="properties"
              :position="position"
              :source="position.source"
              @preview="position.source = false"
            >
              <template #comments>
                <CommentPanel
                  v-if="discussion"
                  v-bind="discussion"
                  @invalidate="recheckDiscussion"
                />
              </template>
            </DocumentSurface>
          </div>
          <DocumentSidePanel v-if="canCompare" :open="compare" comparison>
            <ReferencePane
              v-if="compare"
              v-model="referenceId"
              :entries="entries"
              :book-id="book.id"
              :current-id="current.id"
              :zoom="zoom"
              :stale="unavailable"
              @close="closeComparison"
              @invalidate="revalidate"
            />
          </DocumentSidePanel>
        </div>
      </TabsContent>
      <Skeleton v-else-if="busy" class="m-6 h-16" />
      <ScrollArea
        v-else
        viewport-label="文集概览"
        class="min-h-0 min-w-0 flex-1 overflow-hidden [&>[data-slot=scroll-area-viewport]]:overscroll-contain [&>[data-slot=scroll-area-viewport]>div]:grid [&>[data-slot=scroll-area-viewport]>div]:min-h-full"
      >
        <LoadError
          v-if="problem && !nodeOpen && !versionOpen"
          :error="problem"
          @retry="refresh"
        />
        <Empty v-else>
          <EmptyHeader>
            <EmptyMedia variant="icon"><BookOpen /></EmptyMedia>
            <EmptyTitle>{{ book.name }}</EmptyTitle>
            <EmptyDescription>{{
              edit
                ? "新建文档开始写作，或用目录整理内容。"
                : "这本文集暂无可阅读的文档。"
            }}</EmptyDescription>
          </EmptyHeader>
          <EmptyContent>
            <div v-if="edit" class="flex gap-2">
              <Button :disabled="unavailable" @click="run('doc')"
                ><FilePlus />新建文档</Button
              >
              <Button
                :disabled="unavailable"
                variant="outline"
                @click="run('folder')"
                ><FolderPlus />新建目录</Button
              >
            </div>
            <Button variant="ghost" @click="home"
              ><ChevronLeft />返回文集工作台</Button
            >
          </EmptyContent>
        </Empty>
      </ScrollArea>
    </Tabs>
    <StatusBar v-model="zoom" :words="content.words">
      <DropdownMenu v-if="current && edit && editing">
        <DropdownMenuTrigger as-child
          ><Button
            variant="ghost"
            size="sm"
            class="@[23rem]:w-24 @[36rem]:w-30"
            :aria-label="'编辑模式，' + modes[mode]"
            :title="modes[mode]"
            ><Zap class="@[23rem]:hidden @[36rem]:block" /><span
              class="hidden @[23rem]:inline"
              >{{ modes[mode] }}</span
            ><ChevronDown /></Button
        ></DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <DropdownMenuGroup
            ><DropdownMenuItem
              v-for="(label, id) in modes"
              :key="id"
              @select="mode = id"
              >{{ label }}</DropdownMenuItem
            ></DropdownMenuGroup
          >
        </DropdownMenuContent>
      </DropdownMenu>
      <template #end
        ><IconButton
          v-if="isSupported"
          :label="isFullscreen ? '退出全屏' : '全屏'"
          @click="toggle"
          ><Minimize v-if="isFullscreen" /><Maximize v-else /></IconButton
      ></template>
    </StatusBar>
    <template #dialogs>
      <BookSettings
        v-model:open="settings"
        :loading="catalogLoading"
        :book="book"
        :stale="catalogStale"
        @refresh="emit('refresh')"
      />
      <ShareManager
        v-if="shareUsed && canManageShares(book)"
        v-model:open="sharing"
        :book="book"
        :stale="catalogStale"
        :doc="shareTarget"
        @refresh="emit('refresh')"
      />
      <NodeDialog
        :open="nodeOpen"
        :cmd="modal.cmd"
        :node="modal.node"
        :entries="entries"
        :busy="busy"
        :unavailable="unavailable"
        :write-review="writeReview"
        @check-write="checkWrite"
        @close="dismiss"
        @refresh="emit('refresh')"
        @confirm="confirm"
      />
      <Revisions
        v-if="revisionTarget"
        :open="versionOpen"
        :published-hit="publishedHit"
        :book-id="book.id"
        :doc="revisionTarget"
        :manage="manage"
        :edit="edit"
        :review="revisions === 'review'"
        :busy="busy"
        :unavailable="unavailable"
        :write-review="writeReview"
        @check-write="checkWrite"
        @close="dismiss"
        @denied="
          (error, id) => {
            dismiss();
            revisionDenied(error, id);
          }
        "
        @refresh="emit('refresh')"
        @apply="(cmd, v) => mutate(cmd, revisionTarget, '', '', v)"
      />
      <Dialog :open="!!conflict">
        <DialogLayout :show-close-button="false" size="workspace">
          <DialogHeader
            ><DialogTitle>{{
              recovering ? "发现本地未同步的修改" : "共享草稿有新版本"
            }}</DialogTitle
            ><DialogDescription
              >左侧为最新版本，右侧保留了你的输入。请核对标题和正文，合并后再保存。</DialogDescription
            ></DialogHeader
          >
          <DialogBody class="flex-1"
            ><div v-if="conflict" class="grid gap-4 p-1 sm:grid-cols-2">
              <FieldGroup
                ><Field
                  ><FieldLabel for="remote-title">最新标题</FieldLabel
                  ><Input
                    id="remote-title"
                    readonly
                    :model-value="conflict.title" /></Field
                ><Field
                  ><FieldLabel for="remote-body">最新正文</FieldLabel
                  ><Textarea
                    id="remote-body"
                    readonly
                    class="h-60 sm:h-80"
                    :model-value="conflict.body" /></Field
              ></FieldGroup>
              <FieldGroup
                ><Field :data-invalid="!title.trim()"
                  ><FieldLabel for="merged-title">合并后的标题</FieldLabel
                  ><Input
                    id="merged-title"
                    v-model="title"
                    maxlength="255"
                    required
                    :aria-invalid="!title.trim()"
                    :aria-describedby="
                      !title.trim() ? 'merged-title-error' : undefined
                    "
                  />
                  <FieldError v-if="!title.trim()" id="merged-title-error"
                    >请填写合并后的标题。</FieldError
                  ></Field
                ><Field
                  ><FieldLabel for="merged-body">合并后的正文</FieldLabel
                  ><Textarea
                    id="merged-body"
                    class="h-60 sm:h-80"
                    v-model="body" /></Field
              ></FieldGroup></div
          ></DialogBody>
          <DialogFooter>
            <Button v-if="space.allowExport" variant="ghost" @click="download"
              >下载我的修改</Button
            >
            <AlertDialog>
              <AlertDialogTrigger as-child>
                <Button variant="outline">丢弃本地修改</Button>
              </AlertDialogTrigger>
              <DialogLayout confirmation>
                <AlertDialogHeader>
                  <AlertDialogTitle>丢弃这篇文档的本地修改？</AlertDialogTitle>
                  <AlertDialogDescription
                    >将使用最新共享版本替换本地标题和正文。未同步的修改及合并内容无法恢复。</AlertDialogDescription
                  >
                </AlertDialogHeader>
                <AlertDialogFooter>
                  <AlertDialogCancel>取消</AlertDialogCancel>
                  <AlertDialogAction @click="resolve(false)"
                    >确认丢弃</AlertDialogAction
                  >
                </AlertDialogFooter>
              </DialogLayout>
            </AlertDialog>
            <Button
              v-if="catalogStale"
              variant="outline"
              @click="emit('refresh')"
              >重新加载文集列表</Button
            >
            <Button
              :disabled="!title.trim() || unavailable"
              @click="resolve(true)"
              >保存合并结果</Button
            >
          </DialogFooter>
        </DialogLayout>
      </Dialog>
    </template>
  </WorkspaceLayout>
</template>
