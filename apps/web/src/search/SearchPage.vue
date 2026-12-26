<script setup lang="ts">
import {
  computed,
  ref,
  watch,
  onMounted,
  defineAsyncComponent,
  useTemplateRef,
} from "vue";
import { useMediaQuery } from "@vueuse/core";
import {
  Bookmark,
  BookmarkCheck,
  Columns2,
  Search,
  SearchX,
  CircleHelp,
  ArrowLeft,
  Command,
  RefreshCw,
  Replace,
  SlidersHorizontal,
} from "@lucide/vue";
import WorkspaceLayout from "@/components/WorkspaceLayout.vue";
import PageColumn from "@/components/PageColumn.vue";
import PageSkeleton from "@/components/PageSkeleton.vue";
import DocumentSidePanel from "@/components/DocumentSidePanel.vue";
import WorkspaceTrigger from "@/components/WorkspaceTrigger.vue";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import { Button } from "@/components/ui/button";
import { ScrollArea } from "@/components/ui/scroll-area";
import { Field, FieldError } from "@/components/ui/field";
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from "@/components/ui/input-group";
import OptionSelect from "@/components/OptionSelect.vue";
import { SelectItem } from "@/components/ui/select";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import { Separator } from "@/components/ui/separator";
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyTitle,
  EmptyMedia,
} from "@/components/ui/empty";
import { Skeleton } from "@/components/ui/skeleton";
import BrandFooter from "@/components/BrandFooter.vue";
import IconButton from "@/components/IconButton.vue";
import LoadError from "@/components/LoadError.vue";
import ListPagination from "@/components/ListPagination.vue";
import { vMotion } from "@/lib/motion";
import type { Book, User } from "@/api";
import {
  type SearchState,
  type Condition,
  type Match,
  type Hit,
  type Filter,
  keyOf,
  searchPath,
  parseSearch,
  sameQuery,
  changeFilter,
  filters,
  filterNames,
  filterKeys,
} from "./model";
import SearchSidebar from "./SearchSidebar.vue";
import BookScope from "./BookScope.vue";
import SearchPreview from "./SearchPreview.vue";
import ResultLabel from "./ResultLabel.vue";
import { useResults } from "./useResults";
import { useQueries } from "./useQueries";
import { writable } from "./replace";
import { useSpaces } from "@/spaces/context";
import { scopeFor } from "@/spaces/model";
const ReplaceDialog = defineAsyncComponent(() => import("./ReplaceDialog.vue"));
const props = defineProps<{
  user: User;
  books: Book[];
  state: SearchState;
  stale?: boolean;
}>();
const emit = defineEmits<{
  state: [value: Partial<SearchState>];
  refresh: [];
  back: [];
  visit: [hit: Hit, match: Match];
  quick: [];
}>();
const text = ref(props.state.text);
const replaceOpen = ref(false),
  replaceUsed = ref(false);
const canReplace = computed(() => props.books.some(writable));
function showReplacement() {
  if (blocked.value) return;
  replaceUsed.value = true;
  replaceOpen.value = true;
}
const form = computed(() => parseSearch(text.value));
const parsed = computed(() => parseSearch(props.state.text));
const field = ref<InstanceType<typeof InputGroupInput>>();
const listArea = useTemplateRef<InstanceType<typeof ScrollArea>>("listArea");
const list = computed(() => listArea.value?.viewport);
const wide = useMediaQuery("(min-width: 1024px)");
const compact = useMediaQuery("(max-width: 639px), (max-height: 540px)");
const filtersOpen = ref(false);
const show = ref(wide.value || !!props.state.selected);
const { current: space } = useSpaces();
const { saved, recent, record, clear, toggle } = useQueries(
  scopeFor(props.user.id, space.value.id),
  () => props.books,
);
const isSaved = computed(() =>
  saved.value.some((s) => sameQuery(s, props.state)),
);
const allowed = computed(() => props.books.filter((b) => !b.deleted));
const unavailable = computed(
  () =>
    !!props.state.bookId &&
    !allowed.value.some((b) => b.id === props.state.bookId),
);
const {
  rows,
  loading,
  error,
  invalidQuery,
  total,
  retry,
  received,
  refreshError,
  invalidate,
} = useResults(
  () =>
    unavailable.value
      ? ""
      : searchPath(props.state, props.state.page, props.state.pageSize),
  () => props.books,
);
const blocked = computed(() => props.stale || refreshError.value);
const showQueryError = computed(
  () => invalidQuery.value && text.value.trim() === props.state.text,
);
watch(
  invalidQuery,
  (invalid) => {
    if (invalid && showQueryError.value) field.value?.$el.focus();
  },
  { flush: "post" },
);
const selected = computed(
  () =>
    rows.value.find((hit) => keyOf(hit) === props.state.selected) ??
    (wide.value ? rows.value[0] : undefined),
);
const match = computed(
  () =>
    selected.value?.matches.find((m) => m.version === props.state.version) ??
    selected.value?.matches[0],
);
const pages = computed(() =>
  Math.max(1, Math.ceil(total.value / props.state.pageSize)),
);
const activeBook = computed(() =>
  allowed.value.find((b) => b.id === selected.value?.bookId),
);
// 换页、切换筛选时旧命中会立即清空。宽屏保留预览栏的位置，不保留旧正文。
const preview = computed(
  () =>
    show.value &&
    ((wide.value && loading.value) || (!!selected.value && !!match.value)),
);
// 只记录对照目标和版本。结果刷新后从当前授权的命中重新取值，不能保留过期摘要。
const compareKey = ref("");
const compareVersion = ref(0);
const comparison = computed(() => {
  if (
    !compareKey.value ||
    !wide.value ||
    !preview.value ||
    selected.value?.kind !== "doc"
  )
    return;
  const hit = rows.value.find(
    (item) => keyOf(item) === compareKey.value && item.kind === "doc",
  );
  const source = hit?.matches.find(
    (item) => item.version === compareVersion.value,
  );
  if (!hit || !source || hit === selected.value) return;
  return { hit, source, book: allowed.value.find((b) => b.id === hit.bookId) };
});
const listVisible = computed(
  () => !comparison.value && (wide.value || !preview.value),
);
watch(comparison, (next) => {
  if (!next) compareKey.value = "";
});
function compareWith(hit: Hit) {
  if (blocked.value || !hit.matches.length) return;
  compareVersion.value = hit.matches[0].version;
  compareKey.value = keyOf(hit);
}
watch(
  () => props.state.text,
  (v) => {
    text.value = v;
  },
);
watch(wide, (v) => {
  show.value = v;
});
watch(received, () => {
  if (props.state.page > pages.value) {
    paginate(pages.value);
  }
});
// 窄屏显示预览时列表隐藏，不能对高度为零的容器恢复位置。
watch(
  [received, listVisible],
  () => {
    if (list.value && rows.value.length && listVisible.value)
      list.value.scrollTop = props.state.scroll;
  },
  { flush: "post" },
);
onMounted(() => {
  if (!parsed.value.q) field.value?.$el.focus();
});
function submit(
  next: Condition = { text: text.value, bookId: props.state.bookId },
) {
  const query = { text: next.text.trim(), bookId: next.bookId };
  const reload = sameQuery(query, props.state) && props.state.page === 1;
  text.value = query.text;
  emit("state", {
    ...query,
    page: 1,
    selected: "",
    version: 0,
    scroll: 0,
    previewPosition: { key: "", top: 0 },
  });
  show.value = wide.value;
  if (!parseSearch(query.text).q) {
    field.value?.$el.focus();
    return;
  }
  record(query);
  if (reload) retry();
}
function apply(key: Filter, value: string) {
  const next = changeFilter(text.value, key, value);
  submit({ text: next, bookId: props.state.bookId });
}
function paginate(page: number, pageSize = props.state.pageSize) {
  show.value = wide.value;
  emit("state", {
    page,
    pageSize,
    selected: "",
    version: 0,
    scroll: 0,
    previewPosition: { key: "", top: 0 },
  });
}
function select(hit: Hit) {
  if (blocked.value) return;
  emit("state", { selected: keyOf(hit), version: hit.matches[0].version });
  show.value = true;
}
function closePreview() {
  if (comparison.value) {
    compareKey.value = "";
    return;
  }
  show.value = false;
  emit("state", { selected: "", version: 0 });
}
function visit(hit: Hit, source: Match) {
  if (blocked.value) return;
  emit("visit", hit, source);
}
function rememberPosition() {
  if (list.value && rows.value.length && listVisible.value)
    emit("state", { scroll: list.value.scrollTop });
}
function refreshAfterWrite() {
  // 替换可能改变版本或遇到撤权，此时不能再把旧命中视为有效快照。
  invalidate();
  void retry();
}
</script>
<template>
  <WorkspaceLayout>
    <template #sidebar>
      <SearchSidebar
        :saved="saved"
        :recent="recent"
        :query="state"
        :books="books"
        :stale="stale"
        @refresh="emit('refresh')"
        @apply="submit"
        @clear="clear"
        @remove="toggle"
        @back="emit('back')"
      />
    </template>
    <header class="shrink-0 px-3 md:px-4">
      <PageColumn size="wide">
        <template #navigation>
          <WorkspaceTrigger label="切换搜索侧栏" />
          <IconButton label="返回工作区" @click="emit('back')"
            ><ArrowLeft
          /></IconButton>
        </template>
        <div class="flex h-14 min-w-0 items-center gap-2">
          <h1
            class="min-w-0 truncate text-lg font-semibold"
            :title="space.name"
          >
            在{{ space.name }}中搜索
          </h1>
          <div class="ml-auto flex items-center gap-1">
            <IconButton
              v-if="stale"
              label="重新加载文集列表"
              @click="emit('refresh')"
              ><RefreshCw
            /></IconButton>
            <Button
              v-if="canReplace"
              :disabled="blocked"
              variant="outline"
              size="sm"
              aria-label="批量替换"
              title="批量替换"
              @click="showReplacement"
              ><Replace /><span class="max-sm:hidden">批量替换</span></Button
            >
            <Button
              variant="ghost"
              size="sm"
              aria-label="快速打开"
              title="快速打开"
              @click="emit('quick')"
              ><Command /><span class="max-sm:hidden">快速打开</span></Button
            >
            <Popover>
              <PopoverTrigger as-child
                ><Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label="搜索语法帮助"
                  title="搜索语法帮助"
                  ><CircleHelp /></Button
              ></PopoverTrigger>
              <PopoverContent align="end" class="p-0">
                <ScrollArea
                  fit-content
                  viewport-label="搜索语法帮助"
                  class="max-h-(--reka-popover-content-available-height)"
                >
                  <div class="grid gap-2 p-4 text-sm wrap-anywhere">
                    <strong>组合搜索条件</strong>
                    <p>
                      空格分隔的词需要同时出现。用英文双引号保留短语，用减号排除词语。
                    </p>
                    <code>"Vue 3" 组件 -示例</code>
                    <p>筛选项与输入框中的指令同步。文集范围可单独选择。</p>
                    <code>kind:doc scope:title source:draft</code>
                    <p>
                      智能匹配优先显示原词，也会搜索拼音、首字母和近似词。可在「匹配方式」中切换，英文双引号内始终按原词搜索。
                    </p>
                    <code>mode:pinyin zjtx</code>
                  </div>
                </ScrollArea>
              </PopoverContent>
            </Popover>
          </div>
        </div>
      </PageColumn>
    </header>
    <Separator />
    <div class="flex min-h-0 min-w-0 flex-1 flex-col px-3 md:px-4">
      <PageColumn size="wide" class="flex min-h-0 flex-1 flex-col">
        <Collapsible
          v-show="wide || !preview"
          :open="!compact || filtersOpen"
          @update:open="filtersOpen = $event"
          class="grid min-w-0 shrink-0 grid-cols-1 gap-2 py-2"
        >
          <Field :data-invalid="showQueryError" class="min-w-0 gap-2">
            <form
              novalidate
              class="flex items-center gap-2"
              @submit.prevent="submit()"
            >
              <InputGroup class="min-w-0 flex-1">
                <InputGroupInput
                  v-model="text"
                  ref="field"
                  type="search"
                  maxlength="512"
                  aria-label="搜索关键词"
                  :aria-invalid="showQueryError"
                  :aria-describedby="
                    showQueryError ? 'search-query-error' : undefined
                  "
                  placeholder="输入关键词或搜索条件…"
                  autocomplete="off"
                />
                <InputGroupAddon><Search /></InputGroupAddon>
              </InputGroup>
              <Button type="submit">搜索</Button>
              <CollapsibleTrigger v-if="compact" as-child>
                <Button
                  type="button"
                  variant="outline"
                  aria-label="筛选条件"
                  title="筛选条件"
                >
                  <SlidersHorizontal /><span class="max-sm:hidden">筛选</span>
                </Button>
              </CollapsibleTrigger>
              <IconButton
                type="button"
                :label="isSaved ? '取消保存搜索' : '保存搜索条件'"
                :disabled="
                  !parsed.q ||
                  state.text !== text.trim() ||
                  unavailable ||
                  !!error ||
                  blocked ||
                  loading
                "
                @click="toggle(state)"
                ><BookmarkCheck v-if="isSaved" /><Bookmark v-else
              /></IconButton>
            </form>
            <CollapsibleContent class="min-w-0">
              <ScrollArea
                fit-content
                class="max-h-[24dvh]"
                :viewport-tabindex="-1"
              >
                <div class="flex min-w-0 flex-wrap items-center gap-2 p-1">
                  <div class="w-44 max-w-full">
                    <BookScope
                      :model-value="state.bookId"
                      :books="allowed"
                      :aria-invalid="unavailable"
                      @update:model-value="submit({ text, bookId: $event })"
                    />
                  </div>
                  <OptionSelect
                    v-for="key in filterKeys"
                    :key="key"
                    class="w-32"
                    :aria-label="filterNames[key]"
                    :model-value="form.values[key]"
                    @update:model-value="apply(key, String($event))"
                  >
                    <SelectItem
                      v-for="(label, value) in filters[key]"
                      :key="value"
                      :value="value"
                      >{{ label }}</SelectItem
                    >
                  </OptionSelect>
                  <Button
                    size="sm"
                    variant="ghost"
                    @click="submit({ text: form.q, bookId: '' })"
                    >清除筛选</Button
                  >
                </div>
              </ScrollArea>
            </CollapsibleContent>
            <FieldError v-if="showQueryError" id="search-query-error">{{
              error
            }}</FieldError>
          </Field>
        </Collapsible>
        <Separator />
        <div class="@container flex min-h-0 flex-1">
          <section
            v-show="listVisible"
            class="flex min-h-0 min-w-0 flex-1 flex-col"
            aria-label="搜索结果"
          >
            <div class="flex h-12 shrink-0 items-center justify-between">
              <h2 class="text-sm font-medium" role="status">
                搜索结果<template v-if="loading && !rows.length"
                  ><span class="sr-only">正在搜索…</span></template
                >
                <template v-else-if="parsed.q && !error && !unavailable">
                  · {{ total }}</template
                >
              </h2>
              <IconButton
                v-if="refreshError || (parsed.q && !unavailable && !error)"
                :label="refreshError ? '重新加载搜索结果' : '刷新搜索结果'"
                :disabled="loading"
                @click="retry"
                ><RefreshCw
              /></IconButton>
            </div>
            <ScrollArea
              class="-ml-2 min-h-0 min-w-0 flex-1 overflow-hidden [&>[data-slot=scroll-area-viewport]]:overscroll-contain"
              ref="listArea"
              viewport-label="搜索结果"
              @viewport-scroll="rememberPosition"
            >
              <div
                v-motion:layout="listVisible && !!rows.length"
                class="px-2 pb-2"
              >
                <Empty v-if="unavailable"
                  ><EmptyHeader
                    ><EmptyTitle>无法访问这本文集</EmptyTitle
                    ><EmptyDescription
                      >请重新选择文集范围。</EmptyDescription
                    ></EmptyHeader
                  ></Empty
                >
                <p
                  v-else-if="invalidQuery"
                  class="px-2 text-sm text-muted-foreground"
                >
                  请调整关键词或筛选条件后重新搜索。
                </p>
                <LoadError v-else-if="error" :error="error" @retry="retry" />
                <div v-else-if="loading && !rows.length" class="grid gap-3 p-2">
                  <Skeleton v-for="i in 3" :key="i" class="h-16" />
                </div>
                <Empty v-else-if="!rows.length">
                  <EmptyHeader
                    ><EmptyMedia variant="icon"
                      ><SearchX v-if="parsed.q" /><Search v-else
                    /></EmptyMedia>
                    <EmptyTitle>{{
                      parsed.q ? "没有匹配的内容" : "搜索你能访问的内容"
                    }}</EmptyTitle>
                    <EmptyDescription>{{
                      parsed.q
                        ? "尝试缩短关键词，或调整文集和版本范围。"
                        : "搜索文集、目录、标题和正文。用空格组合多个关键词。"
                    }}</EmptyDescription>
                  </EmptyHeader>
                </Empty>
                <div v-else class="grid min-w-0 grid-cols-1 gap-1">
                  <div
                    v-for="hit in rows"
                    :key="keyOf(hit)"
                    class="flex min-w-0 items-center gap-1"
                  >
                    <Button
                      :variant="
                        preview && selected === hit ? 'secondary' : 'ghost'
                      "
                      :aria-pressed="preview && selected === hit"
                      :disabled="blocked"
                      class="h-auto min-w-0 flex-1 justify-start py-3"
                      @click="select(hit)"
                      @dblclick="visit(hit, hit.matches[0])"
                    >
                      <ResultLabel :hit="hit" :terms="parsed.terms" />
                    </Button>
                    <div
                      v-if="wide && preview && hit.kind === 'doc'"
                      class="w-8 shrink-0"
                    >
                      <IconButton
                        v-if="selected?.kind === 'doc' && selected !== hit"
                        :label="'与「' + hit.title + '」对照'"
                        :disabled="blocked"
                        @click="compareWith(hit)"
                        ><Columns2
                      /></IconButton>
                    </div>
                  </div>
                </div>
              </div>
            </ScrollArea>
          </section>
          <SearchPreview
            v-if="comparison"
            class="flex-1"
            comparing
            :hit="comparison.hit"
            :match="comparison.source"
            :terms="[...parsed.terms, ...(comparison.source.highlights ?? [])]"
            :book="comparison.book"
            :stale="blocked"
            :position="{ key: '', top: 0 }"
            @version="compareVersion = $event"
            @visit="visit(comparison.hit, comparison.source)"
            @close="compareKey = ''"
            @invalidate="invalidate"
          />
          <DocumentSidePanel
            :open="preview"
            :comparison="!!comparison"
            :full-width="!wide"
            preview
          >
            <SearchPreview
              v-if="preview && selected && match"
              class="flex-1"
              :comparing="!!comparison"
              :hit="selected"
              :match="match"
              :terms="[...parsed.terms, ...(match.highlights ?? [])]"
              :book="activeBook"
              :stale="blocked"
              :show-retry="refreshError && (!wide || !!comparison)"
              :refreshing="loading"
              :position="state.previewPosition"
              @remember="emit('state', { previewPosition: $event })"
              @version="
                emit('state', { selected: keyOf(selected), version: $event })
              "
              @visit="visit(selected, match)"
              @close="closePreview"
              @invalidate="invalidate"
              @retry="retry"
            />
            <PageSkeleton
              v-else-if="preview && loading"
              label="正在读取预览…"
            />
          </DocumentSidePanel>
        </div>
        <div
          v-show="listVisible && !!parsed.q && !unavailable"
          class="grid min-w-0 shrink-0 grid-cols-1"
        >
          <Separator />
          <div class="min-w-0 py-2">
            <ListPagination
              :total="!!error || (loading && !rows.length) ? null : total"
              :page="state.page"
              :page-size="state.pageSize"
              :page-count="pages"
              :sizes="[10, 20, 50]"
              :disabled="loading || !!error || blocked"
              @page="paginate($event)"
              @size="paginate(1, $event)"
            />
          </div>
        </div>
      </PageColumn>
    </div>
    <Separator /><BrandFooter class="[@media(max-height:540px)]:hidden" />
    <template #dialogs>
      <ReplaceDialog
        v-if="replaceUsed"
        v-model:open="replaceOpen"
        :books="books"
        :stale="blocked"
        :query="{ text, bookId: state.bookId }"
        @refresh="stale ? emit('refresh') : retry()"
        @changed="refreshAfterWrite"
      />
    </template>
  </WorkspaceLayout>
</template>
