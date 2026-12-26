<script setup lang="ts">
import BrandMark from "@/components/BrandMark.vue";
import WorkspacePreferences from "@/components/WorkspacePreferences.vue";
import SearchTrigger from "@/search/SearchTrigger.vue";
import { computed, nextTick, ref, watch } from "vue";
import {
  BookOpen,
  Library,
  FilePlus,
  FolderPlus,
  Search,
  Star,
  Files,
  Trash2,
  ClipboardCheck,
  Settings,
  FilePenLine,
} from "@lucide/vue";
import {
  Sidebar,
  SidebarHeader,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuItem,
  SidebarMenuButton,
  SidebarSeparator,
  SidebarTrigger,
  useSidebar,
} from "@/components/ui/sidebar";
import SpaceSwitcher from "@/spaces/SpaceSwitcher.vue";
import AccountMenu from "@/spaces/AccountMenu.vue";
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from "@/components/ui/input-group";
import { Empty, EmptyDescription } from "@/components/ui/empty";
import { Kbd } from "@/components/ui/kbd";
import IconButton from "@/components/IconButton.vue";
import { roles } from "@/team/team";
import type { User, Book } from "@/api";
import {
  tree,
  ancestors,
  type Command,
  type Entry,
  type Filter,
} from "./model";
import NodeTree from "./NodeTree.vue";
const props = defineProps<{
  book: Book;
  user: User;
  entries: Entry[];
  selected?: Entry;
  edit: boolean;
  manage: boolean;
  unavailable: boolean;
  pending: boolean;
}>();
const emit = defineEmits<{
  home: [];
  settings: [];
  choose: [entry: Entry, focusTab: boolean];
  run: [cmd: Command, n?: Entry];
  history: [folder: Entry];
}>();
const expanded = ref(new Set<string>());
const query = ref("");
const filter = ref<Filter>("all");
const { isMobile, setOpenMobile, setOpen } = useSidebar();
const filters = computed(() => {
  const items: { id: Filter; label: string; icon: typeof Files }[] = [
    { id: "all", label: "全部文档", icon: Files },
    { id: "starred", label: "我的收藏", icon: Star },
  ];
  if (props.book.role !== "reader") {
    items.push({ id: "drafts", label: "未发布修改", icon: FilePenLine });
    if (props.book.review || props.entries.some((n) => n.pending))
      items.push({ id: "pending", label: "待审核", icon: ClipboardCheck });
  }
  if (props.book.role === "owner" || props.book.role === "admin")
    items.push({ id: "trash", label: "回收站", icon: Trash2 });
  return items;
});
const groups = computed(() => tree(props.entries, filter.value, query.value));
function choose(n: Entry) {
  if (n.kind === "folder") {
    reveal(n);
    return;
  }
  setOpenMobile(false);
  emit("choose", n, isMobile.value);
}
function run(cmd: Command, n?: Entry) {
  setOpenMobile(false);
  emit("run", cmd, n);
}
function history(folder: Entry) {
  setOpenMobile(false);
  emit("history", folder);
}
function reveal(n: Entry) {
  filter.value = "all";
  query.value = "";
  for (const p of ancestors(n, props.entries)) expanded.value.add(p.id);
  expanded.value.add(n.id);
}
async function revealFolder(folder: Entry) {
  reveal(folder);
  if (isMobile.value) setOpenMobile(true);
  else setOpen(true);
  await nextTick();
  // 等待移动端弹层和折叠项挂载并处理默认焦点，再聚焦目标目录。
  await new Promise<void>((resolve) => requestAnimationFrame(() => resolve()));
  const target = document.getElementById("tree-entry-" + folder.id);
  target?.focus({ preventScroll: true });
  target?.scrollIntoView({ block: "center" });
}
defineExpose({ reveal, revealFolder });
watch(
  () => props.selected?.id,
  () => {
    if (props.selected)
      for (const p of ancestors(props.selected, props.entries))
        expanded.value.add(p.id);
  },
);
watch(isMobile, () => setOpenMobile(false));
function first(e: KeyboardEvent) {
  if (e.isComposing || e.keyCode === 229) return;
  const item = groups.value
    .get("")
    ?.find((n) => n.kind === "doc" && !n.deleted);
  if (item) choose(item);
}
function clearQuery(e: KeyboardEvent) {
  if (e.isComposing || e.keyCode === 229 || !query.value) return;
  e.preventDefault();
  query.value = "";
}
</script>
<template>
  <Sidebar>
    <SidebarHeader class="gap-4 p-4">
      <div class="flex items-center gap-2">
        <BrandMark />
        <SidebarTrigger v-if="isMobile" class="ml-auto" aria-label="关闭侧栏" />
      </div>
      <SpaceSwitcher /><SearchTrigger />
    </SidebarHeader>
    <SidebarSeparator />
    <SidebarContent>
      <SidebarGroup role="navigation" aria-label="工作区导航">
        <SidebarMenu>
          <SidebarMenuItem
            ><SidebarMenuButton @click="emit('home')"
              ><Library /><span>文集工作台</span></SidebarMenuButton
            ></SidebarMenuItem
          >
          <SidebarMenuItem v-for="item in filters" :key="item.id">
            <SidebarMenuButton
              :is-active="filter === item.id"
              :aria-pressed="filter === item.id"
              @click="
                filter = item.id;
                query = '';
              "
              ><component :is="item.icon" /><span>{{
                item.label
              }}</span></SidebarMenuButton
            >
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarGroup>
      <SidebarSeparator />
      <SidebarGroup class="gap-2 pb-0">
        <div class="flex items-center">
          <SidebarGroupLabel class="min-w-0 flex-1 gap-2"
            ><BookOpen /><span class="truncate" :title="book.name">{{
              book.name
            }}</span></SidebarGroupLabel
          >
          <template v-if="edit">
            <IconButton
              label="新建目录"
              :disabled="unavailable"
              @click="run('folder')"
              ><FolderPlus
            /></IconButton>
            <IconButton
              label="新建文档"
              :disabled="unavailable"
              @click="run('doc')"
              ><FilePlus
            /></IconButton>
          </template>
        </div>
        <InputGroup>
          <InputGroupInput
            v-model="query"
            type="search"
            aria-label="搜索文档标题"
            placeholder="筛选文档标题"
            @keydown.enter="first"
            @keydown.esc="clearQuery"
          />
          <InputGroupAddon><Search /></InputGroupAddon>
          <InputGroupAddon v-if="query" align="inline-end"
            ><Kbd>Esc</Kbd></InputGroupAddon
          >
        </InputGroup>
      </SidebarGroup>
      <SidebarGroup role="navigation" aria-label="文集目录">
        <SidebarGroupLabel v-if="filter === 'trash' && book.archived">
          文集已归档，取消归档后可恢复。
        </SidebarGroupLabel>
        <NodeTree
          v-if="groups.size"
          :groups="groups"
          parent=""
          :active="selected?.id"
          :expanded="expanded"
          :edit="edit"
          :manage="manage"
          :archived="book.archived"
          :can-read-history="book.role !== 'reader'"
          :history="history"
          :unavailable="unavailable"
          :choose="choose"
          :run="run"
        />
        <Empty v-else-if="!pending" class="px-2 md:px-2"
          ><EmptyDescription>{{
            query
              ? "没有匹配的标题"
              : filter === "trash"
                ? "回收站为空"
                : "这里还没有文档"
          }}</EmptyDescription></Empty
        >
      </SidebarGroup>
    </SidebarContent>
    <SidebarSeparator />
    <SidebarFooter class="flex-row items-center gap-2 p-3">
      <AccountMenu :caption="roles[book.role]" />
      <WorkspacePreferences />
      <IconButton
        label="文集设置"
        :disabled="unavailable"
        @click="
          setOpenMobile(false);
          emit('settings');
        "
        ><Settings
      /></IconButton>
    </SidebarFooter>
  </Sidebar>
</template>
