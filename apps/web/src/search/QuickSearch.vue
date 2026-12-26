<script setup lang="ts">
import { useSpaces } from "@/spaces/context";
import DialogBody from "@/components/DialogBody.vue";
import DialogLayout from "@/components/DialogLayout.vue";
import { computed, nextTick, ref, useId, watch } from "vue";
import { ArrowRight, Bookmark, History, Search } from "@lucide/vue";
import { Button } from "@/components/ui/button";
import { Field, FieldError } from "@/components/ui/field";
import {
  Dialog,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  Command,
  CommandItem,
  CommandList,
  CommandGroup,
} from "@/components/ui/command";
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from "@/components/ui/input-group";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Empty, EmptyDescription } from "@/components/ui/empty";
import { Kbd } from "@/components/ui/kbd";
import { Skeleton } from "@/components/ui/skeleton";
import { Separator } from "@/components/ui/separator";
import LoadError from "@/components/LoadError.vue";
import type { Book } from "@/api";
import {
  keyOf,
  parseSearch,
  changeFilter,
  searchPath,
  type Hit,
  type Condition,
  type Match,
} from "./model";
import { useResults } from "./useResults";
import { useQueries } from "./useQueries";
import ResultLabel from "./ResultLabel.vue";
const { current: space } = useSpaces();
const props = defineProps<{ userId: string; books: Book[]; stale: boolean }>();
const opened = defineModel<boolean>("open", { required: true });
const emit = defineEmits<{
  refresh: [];
  full: [query: Condition];
  visit: [hit: Hit, match: Match];
}>();
const text = ref(""),
  quick = ref("all"),
  selected = ref(0);
const condition = computed(() => ({
  text:
    quick.value === "quick"
      ? changeFilter(text.value, "scope", "quick")
      : text.value,
  bookId: "",
}));
const parsed = computed(() => parseSearch(condition.value.text));
const { recent, saved, record } = useQueries(props.userId, () => props.books);
const { rows, loading, total, error, invalidQuery, refreshError, retry } =
  useResults(
    () => (opened.value ? searchPath(condition.value, 1, 8) : ""),
    () => props.books,
    220,
  );
const blocked = computed(() => props.stale || refreshError.value);
const field = ref<InstanceType<typeof InputGroupInput>>();
const resultsId = useId();
const activeId = ref<string>();
watch(
  [selected, rows, blocked],
  () => {
    const target = document
      .getElementById(resultsId)
      ?.querySelector<HTMLElement>(
        '[data-search-item="' + selected.value + '"]',
      );
    activeId.value = blocked.value ? undefined : target?.id;
  },
  { flush: "post" },
);
function focus() {
  field.value?.$el.focus();
}
watch(opened, (show) => {
  if (show) {
    text.value = "";
    quick.value = "all";
    selected.value = 0;
  }
});
watch(rows, () => {
  selected.value = 0;
});
watch(quick, () => nextTick(focus));
function full(query = condition.value) {
  if (!invalidQuery.value && parseSearch(query.text).q) record(query);
  emit("full", query);
}
function visit(hit: Hit) {
  if (blocked.value) return;
  record(condition.value);
  emit("visit", hit, hit.matches[0]);
}
function onKey(e: KeyboardEvent) {
  if (e.isComposing || e.keyCode === 229) return;
  if (e.key === "Enter") {
    e.preventDefault();
    if (invalidQuery.value && !e.ctrlKey && !e.metaKey) return;
    const target = rows.value[selected.value];
    if (e.ctrlKey || e.metaKey || !target) full();
    else visit(target);
  } else if (
    rows.value.length &&
    (e.key === "ArrowDown" || e.key === "ArrowUp")
  ) {
    e.preventDefault();
    selected.value =
      (rows.value.length + selected.value + (e.key === "ArrowDown" ? 1 : -1)) %
      rows.value.length;
    nextTick(() =>
      document
        .getElementById(resultsId)
        ?.querySelector('[data-search-item="' + selected.value + '"]')
        ?.scrollIntoView({ block: "nearest" }),
    );
  }
}
</script>
<template>
  <Dialog v-model:open="opened">
    <DialogLayout size="panel" class="gap-3" @open-auto-focus.prevent="focus">
      <DialogHeader class="min-w-0 pr-6">
        <DialogTitle class="flex items-center max-sm:justify-center"
          >在<span class="truncate" :title="space.name">{{ space.name }}</span
          ><span class="shrink-0">中搜索</span></DialogTitle
        >
        <DialogDescription class="sr-only"
          >搜索你有权访问的文集、目录和文档。使用方向键选择，回车打开。</DialogDescription
        >
      </DialogHeader>
      <Field :data-invalid="invalidQuery" class="min-w-0 shrink-0 gap-1">
        <InputGroup>
          <InputGroupInput
            v-model="text"
            ref="field"
            type="search"
            maxlength="512"
            aria-label="全局搜索关键词"
            :aria-invalid="invalidQuery"
            :aria-describedby="invalidQuery ? 'quick-query-error' : undefined"
            :aria-controls="rows.length ? resultsId : undefined"
            :aria-activedescendant="activeId"
            aria-autocomplete="list"
            :placeholder="
              quick === 'quick'
                ? '输入文档标题或目录路径…'
                : '搜索文集、文档和正文，支持拼音与首字母…'
            "
            autocomplete="off"
            @keydown="onKey"
          />
          <InputGroupAddon><Search /></InputGroupAddon>
        </InputGroup>
      </Field>
      <Tabs v-model="quick" class="shrink-0 self-start"
        ><TabsList aria-label="快捷搜索范围"
          ><TabsTrigger value="all">全部内容</TabsTrigger
          ><TabsTrigger value="quick">标题与路径</TabsTrigger></TabsList
        ></Tabs
      >
      <DialogBody
        v-if="invalidQuery || !parsed.q || error || !rows.length"
        class="flex-1"
      >
        <FieldError v-if="invalidQuery" id="quick-query-error">{{
          error
        }}</FieldError>
        <template v-else-if="!parsed.q">
          <div
            v-for="group in [
              { name: '已保存', items: saved, icon: Bookmark },
              { name: '最近搜索', items: recent, icon: History },
            ]"
            :key="group.name"
          >
            <template v-if="group.items.length">
              <p class="px-2 py-1 text-xs text-muted-foreground">
                {{ group.name }}
              </p>
              <Button
                v-for="item in group.items.slice(0, 4)"
                :key="item.bookId + item.text"
                variant="ghost"
                class="w-full justify-start"
                @click="full(item)"
                ><component :is="group.icon" /><span class="truncate">{{
                  item.text
                }}</span
                ><span
                  v-if="item.bookId"
                  class="ml-auto truncate text-xs text-muted-foreground"
                  >{{ books.find((b) => b.id === item.bookId)?.name }}</span
                ></Button
              >
            </template>
          </div>
          <Empty v-if="!recent.length && !saved.length"
            ><EmptyDescription
              >用英文双引号搜索完整短语，用减号排除词语。<br />试试 "组件通信"
              或 Vue -路由</EmptyDescription
            ></Empty
          >
        </template>
        <LoadError v-else-if="error" :error="error" @retry="retry" />
        <div v-else-if="loading && !rows.length" role="status">
          <span class="sr-only">正在搜索…</span>
          <Skeleton class="h-24" />
        </div>
        <Empty v-else
          ><EmptyDescription
            >没有匹配的内容，试试其他关键词。</EmptyDescription
          ></Empty
        >
      </DialogBody>
      <Command
        v-else-if="rows.length"
        class="h-auto min-h-0 flex-1"
        keep-focus-on-value-change
        :model-value="keyOf(rows[selected] ?? rows[0])"
      >
        <CommandList
          :id="resultsId"
          class="min-h-0 max-h-none flex-1"
          aria-label="快捷搜索结果"
        >
          <CommandGroup>
            <CommandItem
              v-for="(hit, i) in rows"
              :key="keyOf(hit)"
              :value="keyOf(hit)"
              :aria-label="hit.title"
              :data-search-item="i"
              :disabled="blocked"
              @pointermove="selected = i"
              @select="visit(hit)"
            >
              <ResultLabel :hit="hit" :terms="parsed.terms" compact />
            </CommandItem>
          </CommandGroup>
        </CommandList>
      </Command>
      <Separator />
      <div class="flex shrink-0 items-center justify-between gap-2">
        <Button
          v-if="blocked"
          size="sm"
          variant="outline"
          :disabled="loading"
          @click="stale ? emit('refresh') : retry()"
          >重新加载</Button
        >
        <span
          v-else
          class="flex items-center gap-1 text-xs text-muted-foreground max-sm:hidden"
          ><Kbd>↑</Kbd><Kbd>↓</Kbd> 选择 <Kbd>↵</Kbd> 打开</span
        >
        <Button
          variant="outline"
          size="sm"
          class="ml-auto w-48 min-w-0 shrink"
          @click="full()"
          ><span class="truncate">{{
            total && !blocked ? "查看全部 " + total + " 条结果" : "高级搜索"
          }}</span
          ><ArrowRight
        /></Button>
      </div>
    </DialogLayout>
  </Dialog>
</template>
