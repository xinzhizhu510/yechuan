<script setup lang="ts">
import {
  computed,
  defineAsyncComponent,
  inject,
  onScopeDispose,
  ref,
  shallowRef,
  watch,
} from "vue";
import { FolderSearch, Pencil, Plus } from "@lucide/vue";
import {
  SidebarGroup,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSkeleton,
  SidebarMenuAction,
  useSidebar,
} from "@/components/ui/sidebar";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { Button } from "@/components/ui/button";
import IconButton from "@/components/IconButton.vue";
import LoadError from "@/components/LoadError.vue";
import { useRefresh } from "@/composables/useRefresh";
import { message, transientFailure, type Book } from "@/api";
import { toast } from "@/lib/feedback";
import {
  conditionOf,
  sameQuery,
  type Condition,
  type SmartFolder,
} from "./model";
import { searchApi } from "./api";
import { openResults } from "./navigation";
import { searchScope } from "./useResults";

const FolderDialog = defineAsyncComponent(() => import("./FolderDialog.vue"));
const props = defineProps<{
  books: Book[];
  query?: Condition;
  stale?: boolean;
}>();
const emit = defineEmits<{ apply: [query: Condition]; refresh: [] }>();
const navigate = inject(openResults)!;
const { setOpenMobile } = useSidebar();
const folders = shallowRef<SmartFolder[]>([]);
const error = ref("");
const loading = ref(false);
const loaded = ref(false);
const blocked = computed(() => props.stale || !!error.value);
const opened = ref(false);
const editing = shallowRef<SmartFolder>();
const access = computed(() => searchScope(props.books));
const visible = computed(() =>
  folders.value.filter(
    (f) =>
      !f.bookId || props.books.some((b) => !b.deleted && b.id === f.bookId),
  ),
);
let pending: AbortController | undefined;
async function refresh() {
  pending?.abort();
  pending = new AbortController();
  const { signal } = pending;
  loading.value = true;
  try {
    const data = await searchApi.folders(signal);
    if (signal.aborted) return;
    folders.value = data;
    loaded.value = true;
    error.value = "";
    return true;
  } catch (e) {
    if (signal.aborted) return;
    if (loaded.value && transientFailure(e)) {
      if (!error.value)
        toast.error("智能文件夹刷新失败，已保留上次结果。请重新加载后再操作。");
    } else {
      folders.value = [];
      loaded.value = false;
      opened.value = false;
    }
    error.value = message(e);
    return false;
  } finally {
    if (!signal.aborted) loading.value = false;
  }
}
watch(
  access,
  () => {
    if (
      editing.value?.bookId &&
      !visible.value.some((f) => f.id === editing.value?.id)
    )
      opened.value = false;
    folders.value = [];
    loaded.value = false;
    error.value = "";
    void refresh();
  },
  { immediate: true },
);
useRefresh(async () => {
  if (!opened.value && !loading.value && (!error.value || loaded.value))
    return refresh();
}, 30000);
onScopeDispose(() => pending?.abort());
function edit(folder?: SmartFolder) {
  if (blocked.value) return;
  editing.value = folder;
  opened.value = true;
}
function select(folder: SmartFolder) {
  if (blocked.value) return;
  setOpenMobile(false);
  if (props.query) emit("apply", conditionOf(folder));
  else navigate(conditionOf(folder));
}
function changed(id: string) {
  folders.value = folders.value.filter((f) => f.id !== id);
  void refresh();
}
</script>
<template>
  <SidebarGroup v-if="query || visible.length || error" aria-label="智能文件夹">
    <div class="flex items-center">
      <SidebarGroupLabel class="flex-1">智能文件夹</SidebarGroupLabel>
      <IconButton
        v-if="query"
        label="新建智能文件夹"
        :disabled="blocked || loading"
        @click="edit()"
        ><Plus
      /></IconButton>
    </div>
    <LoadError
      v-if="error && !loaded"
      :error="error"
      :loading="loading"
      @retry="refresh"
    />
    <Button
      v-else-if="error"
      variant="ghost"
      size="sm"
      class="justify-start"
      :disabled="loading"
      @click="refresh"
      >{{ loading ? "正在加载…" : "重新加载智能文件夹" }}</Button
    >
    <SidebarMenu v-if="visible.length">
      <SidebarMenuItem v-for="folder in visible" :key="folder.id">
        <SidebarMenuButton
          :is-active="!!query && sameQuery(folder, query)"
          :title="folder.name + ' · ' + folder.text"
          :disabled="blocked"
          @click="select(folder)"
        >
          <FolderSearch /><span>{{ folder.name }}</span>
        </SidebarMenuButton>
        <Tooltip v-if="query"
          ><TooltipTrigger as-child>
            <SidebarMenuAction
              :aria-label="'编辑智能文件夹 ' + folder.name"
              :disabled="blocked || loading"
              @click="edit(folder)"
              ><Pencil
            /></SidebarMenuAction> </TooltipTrigger
          ><TooltipContent>编辑智能文件夹</TooltipContent></Tooltip
        >
      </SidebarMenuItem>
    </SidebarMenu>
    <SidebarMenuSkeleton
      v-else-if="!error && loading && !loaded"
      show-icon
      role="status"
      aria-label="正在加载智能文件夹"
    />
    <p
      v-else-if="!error && loaded"
      class="px-2 py-1 text-sm text-muted-foreground"
    >
      保存搜索规则，打开时自动更新。
    </p>
  </SidebarGroup>
  <FolderDialog
    v-if="query"
    v-model:open="opened"
    :editing="editing"
    :query="query"
    :books="books"
    :stale="blocked"
    @changed="changed"
    @refresh="stale ? emit('refresh') : refresh()"
  />
</template>
