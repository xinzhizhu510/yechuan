<script setup lang="ts">
import { go, useSpaces } from "@/spaces/context";
import BrandFooter from "@/components/BrandFooter.vue";
import {
  computed,
  defineAsyncComponent,
  nextTick,
  onBeforeUnmount,
  onMounted,
  ref,
  useTemplateRef,
  watch,
} from "vue";
import WorkspaceLayout from "@/components/WorkspaceLayout.vue";
import PageColumn from "@/components/PageColumn.vue";
import MotionRegion from "@/components/MotionRegion.vue";
import LoadError from "@/components/LoadError.vue";
import { toast } from "@/lib/feedback";
import type { BookListPosition } from "./useBookList";
import { canManageShares } from "@/share/adminApi";
import {
  BookOpen,
  BookPlus,
  ChevronDown,
  Import,
  LayoutGrid,
  List,
  Pin,
  Plus,
  RefreshCw,
  Search,
  Trash2,
} from "@lucide/vue";
import { useWorkspacePreferences } from "@/composables/useWorkspacePreferences";
import { bookApi } from "./api";
import {
  ApiError,
  message,
  transientFailure,
  type Book,
  type User,
} from "@/api";
import { ScrollArea } from "@/components/ui/scroll-area";
import { Button } from "@/components/ui/button";
import { ButtonGroup } from "@/components/ui/button-group";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import {
  Empty,
  EmptyMedia,
  EmptyTitle,
  EmptyHeader,
  EmptyContent,
  EmptyDescription,
} from "@/components/ui/empty";
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from "@/components/ui/input-group";
import { Separator } from "@/components/ui/separator";
import WorkspaceTrigger from "@/components/WorkspaceTrigger.vue";
import BookItem from "./BookItem.vue";
import { useSubmit } from "./team";
import BookSettings from "./BookSettings.vue";
import BooksNav from "./BooksNav.vue";
const { current: space, directory } = useSpaces();
const CopyDialog = defineAsyncComponent(
  () => import("@/spaces/CopyDialog.vue"),
);
const copyId = ref("");
const copyOpen = ref(false);
const copyBook = computed(() =>
  props.books.find((b) => b.id === copyId.value && !b.deleted),
);
const ShareManager = defineAsyncComponent(
  () => import("@/share/ShareManager.vue"),
);
const ImportDialog = defineAsyncComponent(
  () => import("@/transfer/ImportDialog.vue"),
);
const ExportDialog = defineAsyncComponent(
  () => import("@/transfer/ExportDialog.vue"),
);
const props = defineProps<{
  user: User;
  adminPage?: "users" | "storage";
  books: Book[];
  busy?: boolean;
  pending: boolean;
  stale: boolean;
  loadError: string;
  position?: BookListPosition;
  demoAvailable?: boolean;
  demoError?: string;
  demoLoading?: boolean;
}>();
const emit = defineEmits<{
  open: [id: string];
  adminPage: [page?: "users" | "storage"];
  retryDemo: [];
  refresh: [];
  remember: [id: string, state: BookListPosition];
  logout: [];
  seed: [];
}>();
const view = ref(props.position?.view ?? "all");
const group = ref(props.position?.group ?? "");
const search = ref(props.position?.search ?? "");
const { bookLayout } = useWorkspacePreferences();
const layouts = [
  { value: "grid", label: "卡片视图", icon: LayoutGrid },
  { value: "list", label: "列表视图", icon: List },
] as const;
const list = useTemplateRef<InstanceType<typeof ScrollArea>>("list");
function scrollTo(top: number) {
  const viewport = list.value?.viewport;
  if (viewport) viewport.scrollTop = top;
}
onMounted(async () => {
  await nextTick();
  const saved = props.position;
  if (saved && saved.view === view.value && saved.group === group.value)
    scrollTo(saved.scroll);
});
// 仅向当前会话交还浏览位置。返回时重新渲染最新授权列表，不缓存卡片和弹层。
onBeforeUnmount(() => {
  emit("remember", props.user.id, {
    view: view.value,
    group: group.value,
    search: search.value,
    scroll: list.value?.viewport?.scrollTop ?? 0,
  });
});
watch(search, () => scrollTo(0), { flush: "post" });
// 卡片与列表的行高、列数不同，切换时保留视口顶部的文集，不按旧像素定位。
watch(bookLayout, async () => {
  const viewport = list.value?.viewport;
  if (!viewport?.scrollTop) return;
  const top = viewport.getBoundingClientRect().top;
  const anchor = Array.from(
    viewport.querySelectorAll<HTMLElement>("[data-book-id]"),
  ).find((item) => item.getBoundingClientRect().bottom > top);
  const id = anchor?.dataset.bookId;
  if (!anchor || !id) return;
  const before = anchor.getBoundingClientRect();
  const progress = Math.max(0, top - before.top) / Math.max(1, before.height);
  await nextTick();
  if (list.value?.viewport !== viewport) return;
  const after = viewport
    .querySelector(`[data-book-id="${CSS.escape(id)}"]`)
    ?.getBoundingClientRect();
  if (after) viewport.scrollTop += after.top - top + progress * after.height;
});
const editing = ref(false);
const importUsed = ref(false),
  importing = ref(false);
const exporting = ref(false),
  exportId = ref("");
const exportBook = computed(() =>
  props.books.find((b) => b.id === exportId.value && !b.deleted),
);
watch(exportBook, (book) => {
  if (!book) exporting.value = false;
});
watch(
  () => space.value.canCreate,
  (allowed) => {
    if (!allowed) importing.value = false;
  },
);
const sharing = ref(false),
  sharingId = ref("");
const sharedBook = computed(() =>
  props.books.find(
    (book) => book.id === sharingId.value && canManageShares(book),
  ),
);
watch(sharedBook, (book) => {
  if (!book) sharing.value = false;
});
const selected = ref("");
const current = computed(() =>
  props.books.find((b) => b.id === selected.value && !b.deleted),
);
const { busy: posting, submit } = useSubmit((reason) => {
  toast.error(message(reason));
  // 版本过期或写入结果未知时仅复查文集，不能重复发送收藏、置顶或恢复请求。
  if (
    reason instanceof ApiError &&
    (transientFailure(reason) || [403, 404, 409].includes(reason.status))
  )
    emit("refresh");
});
const blocked = computed(
  () =>
    posting.value ||
    !!props.busy ||
    props.pending ||
    props.stale ||
    !!props.loadError,
);
const canCreate = computed(() => space.value.canCreate);
watch([canCreate, () => props.loadError], ([allowed, error]) => {
  if (error || (!allowed && !selected.value)) editing.value = false;
  if (error) importing.value = false;
});
const headings: Record<string, string> = {
  all: "全部文集",
  owned: "我拥有的",
  starred: "我的收藏",
  archived: "已归档",
  deleted: "回收站",
};
const intro: Record<string, string> = {
  owned: "新建的文集和他人转让给你的文集会出现在这里。",
  starred: "点击文集旁的星标，即可在这里找到它。",
  archived: "已归档的文集会保留在这里，内容可继续阅读。",
  deleted: "已删除的文集可以在这里恢复。",
  group: "可以在文集设置的个人偏好中修改分组。",
};
const filtered = computed(() => {
  const term = search.value.trim().toLowerCase();
  return props.books
    .filter((b) => {
      if (
        term &&
        ![b.name, b.description, b.group].some((v) =>
          v.toLowerCase().includes(term),
        )
      )
        return false;
      if (view.value === "deleted") return b.deleted;
      if (b.deleted) return false;
      if (view.value === "archived") return b.archived;
      if (b.archived) return false;
      if (view.value === "owned") return b.role === "owner";
      if (view.value === "starred") return b.starred;
      if (view.value === "group") return b.group === group.value;
      return true;
    })
    .sort(
      (a, b) =>
        Number(b.pinned) - Number(a.pinned) ||
        a.position - b.position ||
        a.name.localeCompare(b.name, "zh") ||
        a.id.localeCompare(b.id),
    );
});
const sections = computed(() => {
  const books = filtered.value;
  // 已经按置顶和个人顺序排好。回收站不展示个人置顶状态。
  const count =
    view.value === "deleted" ? 0 : books.filter((book) => book.pinned).length;
  if (!count) return [{ key: "regular", label: "", books }];
  const pinned = {
    key: "pinned",
    label: "已置顶",
    books: books.slice(0, count),
  };
  return count === books.length
    ? [pinned]
    : [
        pinned,
        { key: "regular", label: "其他文集", books: books.slice(count) },
      ];
});
function select(next: string, name = "") {
  view.value = next;
  group.value = name;
  search.value = "";
  scrollTo(0);
}
watch(
  () => props.books,
  () => {
    if (selected.value && !current.value) editing.value = false;
    if (
      view.value === "group" &&
      !props.books.some(
        (b) => !b.deleted && !b.archived && b.group === group.value,
      )
    )
      select("all");
  },
  { immediate: true },
);
function settings(id = "") {
  if (blocked.value || (!id && !canCreate.value)) return;
  selected.value = id;
  editing.value = true;
}
function quick(book: Book, action: "starred" | "pinned" | "restore") {
  if (blocked.value) return;
  submit(async (signal) => {
    const { group, position, pinned, starred, version } = book;
    await bookApi.change(
      book.id,
      version,
      action === "restore"
        ? { action }
        : {
            action: "preference",
            group,
            position,
            pinned,
            starred,
            [action]: !book[action],
          },
      signal,
    );
    if (signal.aborted) return;
    toast.success(
      action === "restore"
        ? "文集已恢复"
        : action === "pinned"
          ? pinned
            ? "已取消置顶"
            : "文集已置顶"
          : starred
            ? "已取消收藏"
            : "文集已收藏",
    );
    emit("refresh");
    if (action === "restore") select(book.archived ? "archived" : "all");
  });
}
</script>
<template>
  <WorkspaceLayout>
    <template #sidebar>
      <BooksNav
        :books="books"
        :user="user"
        :admin-page="adminPage"
        :busy="posting || !!busy"
        :stale="stale"
        :unavailable="!!loadError"
        :view="view"
        :group="group"
        @select="select"
        @users="emit('adminPage', 'users')"
        @storage="emit('adminPage', 'storage')"
        @logout="emit('logout')"
      />
    </template>
    <header class="shrink-0 px-3 sm:px-6">
      <PageColumn size="wide">
        <template #navigation>
          <WorkspaceTrigger id="books-sidebar-toggle" />
        </template>
        <div class="@container">
          <div
            class="flex min-h-14 min-w-0 flex-wrap items-center gap-x-3 gap-y-2 py-2.5 @min-[54rem]:flex-nowrap"
          >
            <div class="flex min-w-0 flex-1 items-center gap-2">
              <h1
                class="truncate text-lg font-semibold"
                :title="group || headings[view]"
              >
                {{ group || headings[view] }}
              </h1>
              <span
                v-if="!loadError"
                class="text-sm tabular-nums text-muted-foreground max-[400px]:sr-only"
                aria-live="polite"
              >
                {{ filtered.length }}<span class="sr-only">本文集</span>
              </span>
            </div>
            <div
              v-if="!loadError"
              class="order-last flex min-w-0 basis-full items-center gap-2 @min-[54rem]:order-none @min-[54rem]:basis-88"
            >
              <InputGroup class="min-w-0 flex-1">
                <InputGroupInput
                  v-model="search"
                  type="search"
                  aria-label="搜索文集"
                  placeholder="搜索名称、简介或分组"
                />
                <InputGroupAddon><Search /></InputGroupAddon>
              </InputGroup>
              <ButtonGroup aria-label="文集显示方式">
                <Tooltip v-for="item in layouts" :key="item.value">
                  <TooltipTrigger as-child>
                    <Button
                      size="icon"
                      :variant="
                        bookLayout === item.value ? 'secondary' : 'outline'
                      "
                      :aria-label="item.label"
                      :aria-pressed="bookLayout === item.value"
                      @click="bookLayout = item.value"
                      ><component :is="item.icon"
                    /></Button>
                  </TooltipTrigger>
                  <TooltipContent>{{ item.label }}</TooltipContent>
                </Tooltip>
              </ButtonGroup>
            </div>
            <div
              v-if="stale || (canCreate && !loadError)"
              class="ml-auto flex items-center justify-end gap-2 @min-[54rem]:ml-0"
              :class="{ '@min-[54rem]:w-55': canCreate }"
            >
              <Button
                v-if="stale"
                class="min-w-32"
                variant="outline"
                :disabled="pending"
                aria-label="重新加载文集列表"
                @click="emit('refresh')"
              >
                <RefreshCw />{{ pending ? "正在加载…" : "重新加载" }}
              </Button>
              <template v-else>
                <DropdownMenu v-if="demoAvailable || demoError">
                  <DropdownMenuTrigger as-child :disabled="blocked">
                    <Button
                      variant="outline"
                      class="w-21 sm:w-26"
                      :disabled="blocked"
                      aria-label="导入文集"
                    >
                      <Import class="max-sm:hidden" />导入<ChevronDown />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end">
                    <DropdownMenuItem
                      :disabled="blocked"
                      @select="importUsed = importing = true"
                    >
                      <Import />从 MrDoc 或 Markdown 导入
                    </DropdownMenuItem>
                    <DropdownMenuItem
                      v-if="demoError"
                      :title="demoError"
                      :disabled="demoLoading"
                      @select="emit('retryDemo')"
                    >
                      <RefreshCw />{{
                        demoLoading ? "正在加载示例…" : "重新加载示例"
                      }}
                    </DropdownMenuItem>
                    <DropdownMenuItem
                      v-else
                      :disabled="blocked"
                      @select="emit('seed')"
                    >
                      <BookPlus />导入示例文集
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
                <Button
                  v-else
                  variant="outline"
                  class="w-21 sm:w-26"
                  :disabled="blocked"
                  aria-label="导入文集"
                  @click="importUsed = importing = true"
                >
                  <Import class="max-sm:hidden" />导入
                </Button>
                <Button
                  :disabled="blocked"
                  aria-label="新建文集"
                  @click="settings()"
                  ><Plus class="max-[400px]:hidden" /><span
                    >新建<span class="max-[400px]:hidden">文集</span></span
                  ></Button
                >
              </template>
            </div>
          </div>
        </div>
      </PageColumn>
    </header>
    <Separator />
    <ScrollArea
      ref="list"
      viewport-label="文集列表"
      class="min-h-0 min-w-0 flex-1 overflow-hidden [&>[data-slot=scroll-area-viewport]]:overscroll-contain"
    >
      <div class="px-3 pb-8 sm:px-6">
        <PageColumn size="wide">
          <MotionRegion
            preset="workspace"
            :navigation-key="view + '/' + group"
            :layout="bookLayout"
            class="@container flex w-full min-w-0 flex-col gap-7 pt-5"
          >
            <LoadError
              v-if="loadError"
              :error="loadError"
              :loading="pending"
              @retry="emit('refresh')"
            />
            <template v-else-if="filtered.length">
              <section
                v-for="section in sections"
                :key="section.key"
                class="grid min-w-0 gap-3"
              >
                <h2
                  :class="
                    section.label
                      ? 'flex items-center gap-2 text-sm font-medium text-muted-foreground'
                      : 'sr-only'
                  "
                >
                  <Pin v-if="section.key === 'pinned'" class="size-4" />
                  {{ section.label || "文集列表" }}
                </h2>
                <div
                  :class="
                    bookLayout === 'list'
                      ? 'min-w-0 divide-y'
                      : 'grid min-w-0 grid-cols-[repeat(auto-fill,minmax(min(100%,18rem),1fr))] gap-4'
                  "
                >
                  <BookItem
                    v-for="book in section.books"
                    :key="book.id"
                    :data-book-id="book.id"
                    :book="book"
                    :blocked="blocked"
                    :compact="bookLayout === 'list'"
                    @copy="
                      copyId = book.id;
                      copyOpen = true;
                    "
                    @quick="quick(book, $event)"
                    @settings="settings(book.id)"
                    @open="emit('open', book.id)"
                    @export="
                      exportId = book.id;
                      exporting = true;
                    "
                    @share="
                      sharingId = book.id;
                      sharing = true;
                    "
                  />
                </div>
              </section>
            </template>
            <Empty v-else>
              <EmptyHeader>
                <EmptyMedia variant="icon"
                  ><Search v-if="search" /><Trash2
                    v-else-if="view === 'deleted'" /><BookOpen v-else
                /></EmptyMedia>
                <EmptyTitle>{{
                  search
                    ? "没有找到匹配的文集"
                    : view === "all" && canCreate && !books.length
                      ? space.personal
                        ? "这里是你的个人空间"
                        : "创建第一本文集"
                      : "这里还没有文集"
                }}</EmptyTitle>
                <EmptyDescription>{{
                  search
                    ? "尝试其他关键词，或清除搜索条件。"
                    : space.personal && view === "all" && !books.length
                      ? "只有你能管理这里的文档。创建文集开始写作，或从 MrDoc 导入已有内容。"
                      : intro[view] ||
                        (canCreate
                          ? demoAvailable
                            ? "可以从 MrDoc 迁移文集，也可以从示例文章开始。"
                            : "创建新文集，或从 MrDoc 和 Markdown 文件导入。"
                          : "请联系管理员为你添加文集访问权限。")
                }}</EmptyDescription>
              </EmptyHeader>
              <EmptyContent>
                <Button v-if="search" variant="outline" @click="search = ''"
                  >清除搜索</Button
                >
                <div
                  v-else-if="view === 'all' && canCreate"
                  class="flex flex-wrap justify-center gap-2"
                >
                  <Button :disabled="blocked" @click="settings()"
                    ><Plus />创建文集</Button
                  >
                  <Button
                    :disabled="blocked"
                    variant="outline"
                    @click="importUsed = importing = true"
                    ><Import />导入文集</Button
                  >
                  <div
                    class="flex basis-full justify-center gap-2"
                    v-if="space.personal"
                  >
                    <Button
                      variant="link"
                      v-if="directory.canCreateTeam"
                      @click="go('#teams/new')"
                      >创建团队</Button
                    >
                    <Button variant="link" @click="go('#teams/join')"
                      >加入团队</Button
                    >
                  </div>
                  <Button
                    variant="link"
                    v-else-if="space.role !== 'member'"
                    @click="go('#space/invites')"
                    >邀请成员</Button
                  >
                </div>
              </EmptyContent>
            </Empty>
          </MotionRegion>
        </PageColumn>
      </div>
    </ScrollArea>
    <Separator />
    <BrandFooter />
    <template #dialogs>
      <BookSettings
        v-model:open="editing"
        :loading="pending"
        :stale="stale"
        :book="current"
        @refresh="emit('refresh')"
        @created="emit('open', $event)"
      />
      <CopyDialog
        v-if="copyBook && space.personal"
        :key="copyBook.id"
        :book="copyBook"
        :blocked="blocked"
        v-model:open="copyOpen"
      />
      <ImportDialog
        v-if="importUsed && canCreate"
        v-model:open="importing"
        :stale="stale"
        :books="books"
        @refresh="emit('refresh')"
        @visit="emit('open', $event)"
      />
      <ExportDialog
        v-if="exportBook && space.allowExport"
        :key="exportBook.id"
        v-model:open="exporting"
        :stale="stale"
        :book="exportBook"
        @refresh="emit('refresh')"
      />
      <ShareManager
        v-if="sharedBook"
        :key="sharedBook.id"
        v-model:open="sharing"
        :stale="stale"
        :book="sharedBook"
        @refresh="emit('refresh')"
      />
    </template>
  </WorkspaceLayout>
</template>
