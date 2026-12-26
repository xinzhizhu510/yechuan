<script setup lang="ts">
import {
  computed,
  nextTick,
  ref,
  shallowRef,
  watch,
  useId,
  useTemplateRef,
} from "vue";
import {
  ArrowUpRight,
  BookOpen,
  Folder,
  PanelRightClose,
  ExternalLink,
  RefreshCw,
} from "@lucide/vue";
import { Button } from "@/components/ui/button";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Separator } from "@/components/ui/separator";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Empty,
  EmptyHeader,
  EmptyTitle,
  EmptyDescription,
  EmptyMedia,
} from "@/components/ui/empty";
import MarkdownBody from "@/components/MarkdownBody.vue";
import DocumentTitle from "@/components/DocumentTitle.vue";
import { ScrollArea } from "@/components/ui/scroll-area";
import IconButton from "@/components/IconButton.vue";
import LoadError from "@/components/LoadError.vue";
import { vMotion } from "@/lib/motion";
import { render } from "@/workspace";
import { message, ApiError, type Book } from "@/api";
import { nodeApi } from "@/library/api";
import type { Document } from "@/library/model";
import {
  keyOf,
  sourceLabel,
  type Hit,
  type Match,
  type SearchState,
} from "./model";
import HighlightText from "./HighlightText.vue";
const props = defineProps<{
  hit: Hit;
  match: Match;
  book?: Book;
  terms: string[];
  stale?: boolean;
  showRetry?: boolean;
  comparing?: boolean;
  refreshing?: boolean;
  position: SearchState["previewPosition"];
}>();
const emit = defineEmits<{
  visit: [];
  version: [version: number];
  close: [];
  invalidate: [reason: string];
  retry: [];
  remember: [position: SearchState["previewPosition"]];
}>();
const doc = shallowRef<Document>(),
  error = ref(""),
  loading = ref(false),
  attempt = ref(0);
const scope = useId();
const content = computed(() => render(doc.value?.body ?? "", undefined, scope));
const previewArea =
  useTemplateRef<InstanceType<typeof ScrollArea>>("previewArea");
const reader = computed(() => previewArea.value?.viewport);
// 只记位置。重新读取相同的命中版本后再恢复，新版本或其他命中仍按行号定位。
const positionKey = computed(() =>
  [
    keyOf(props.hit),
    props.match.source,
    props.match.version,
    props.match.line,
  ].join("/"),
);
function remember() {
  if (!doc.value || !reader.value?.clientHeight) return;
  emit("remember", { key: positionKey.value, top: reader.value.scrollTop });
}
function windowOpen(url: string) {
  window.open(url, "_blank", "noopener,noreferrer");
}
const destination = computed(
  () => "#book/" + props.hit.bookId + "/" + props.hit.nodeId,
);
watch(
  [
    () => keyOf(props.hit),
    () => props.match.version,
    () => props.match.source,
    () => props.book?.role,
    attempt,
  ],
  async (_, _previous, cleanup) => {
    const controller = new AbortController();
    cleanup(() => controller.abort());
    const { signal } = controller;
    const { hit, match } = props;
    error.value = "";
    doc.value = undefined;
    loading.value = false;
    if (hit.kind !== "doc") return;
    loading.value = true;
    try {
      const api = nodeApi(hit.bookId, signal);
      // 阅读者只读当前发布版。先核对服务端的发布指针，再允许编辑成员预览对应快照。
      const current = await api.read(hit.nodeId);
      if (signal.aborted) return;
      const item =
        match.source === "published" &&
        current.published === match.version &&
        current.version !== match.version
          ? await api.read(hit.nodeId, match.version)
          : current;
      if (signal.aborted) return;
      if (
        item.version !== match.version ||
        (match.source === "published" && item.published !== match.version) ||
        (match.source === "draft" && item.published === match.version)
      ) {
        // 已知命中失效时撤下摘要和预览，由用户重查，避免反复自动选中失效的首项。
        emit("invalidate", "文档版本已变化，请重新加载搜索结果。");
        return;
      }
      doc.value = item;
    } catch (e) {
      if (signal.aborted) return;
      error.value = message(e);
      if (e instanceof ApiError && [401, 403, 404, 409].includes(e.status))
        emit(
          "invalidate",
          "文档已移除、版本或权限已变化，请重新加载搜索结果。",
        );
    } finally {
      if (!signal.aborted) loading.value = false;
    }
  },
  { immediate: true },
);
watch([doc, () => props.match.line], async () => {
  await nextTick();
  const root = reader.value;
  if (!root || !doc.value) return;
  if (props.position.key === positionKey.value) {
    root.scrollTop = props.position.top;
    return;
  }
  root.scrollTop = 0;
  if (!props.match.line) return;
  const target = Array.from(
    root.querySelectorAll<HTMLElement>("[data-line]"),
  ).findLast((el) => Number(el.dataset.line) <= props.match.line);
  if (target)
    root.scrollTop = Math.max(
      0,
      target.getBoundingClientRect().top -
        root.getBoundingClientRect().top -
        36,
    );
});
</script>
<template>
  <section
    :aria-label="comparing ? match.title + '，对照预览' : '搜索预览'"
    class="@container/preview flex min-h-0 min-w-0 flex-col"
  >
    <div
      class="grid shrink-0 grid-cols-[auto_minmax(0,1fr)] items-center gap-2 px-4 py-2 @min-[25rem]/preview:grid-cols-[auto_minmax(0,1fr)_auto]"
    >
      <IconButton
        :label="comparing ? '退出对照，返回结果列表' : '关闭预览'"
        @click="emit('close')"
        ><PanelRightClose
      /></IconButton>
      <Tabs
        v-if="hit.matches.length > 1"
        :model-value="String(match.version)"
        @update:model-value="emit('version', Number($event))"
      >
        <TabsList aria-label="预览版本"
          ><TabsTrigger
            v-for="m in hit.matches"
            :key="m.version"
            :disabled="stale"
            :value="String(m.version)"
            >{{ sourceLabel[m.source] }}</TabsTrigger
          ></TabsList
        >
      </Tabs>
      <span v-else class="flex h-9 items-center text-sm text-muted-foreground"
        >{{ sourceLabel[match.source] }}预览</span
      >
      <span
        class="col-span-full ml-auto flex items-center gap-2 @min-[25rem]/preview:col-span-1"
      >
        <IconButton
          v-if="showRetry"
          label="重新加载搜索结果"
          :disabled="refreshing"
          @click="emit('retry')"
          ><RefreshCw
        /></IconButton>
        <IconButton
          v-if="hit.kind === 'doc'"
          label="新标签打开当前文档"
          :disabled="stale || loading || !!error"
          @click="windowOpen(destination)"
          ><ExternalLink
        /></IconButton>
        <Button
          size="sm"
          :disabled="stale || loading || !!error"
          @click="emit('visit')"
          >{{
            hit.kind === "doc"
              ? "打开文档"
              : hit.kind === "folder"
                ? "定位目录"
                : "打开文集"
          }}<ArrowUpRight
        /></Button>
      </span>
    </div>
    <Separator />
    <ScrollArea
      class="min-h-0 min-w-0 flex-1 overflow-hidden [&>[data-slot=scroll-area-viewport]]:overscroll-contain"
      ref="previewArea"
      :viewport-label="'搜索预览 · ' + match.title"
      @viewport-scroll="remember"
    >
      <div class="px-5 py-4">
        <LoadError v-if="error" :error="error" @retry="attempt++" />
        <div v-else-if="loading" role="status" class="grid gap-4">
          <span class="sr-only">正在读取预览…</span>
          <Skeleton class="h-8 w-2/3" /><Skeleton class="h-20" />
        </div>
        <article
          v-else-if="doc"
          v-motion:document
          class="prose prose-neutral dark:prose-invert mx-auto max-w-3xl wrap-anywhere"
        >
          <div class="mb-3 text-sm text-muted-foreground">
            {{ [hit.bookName, ...(hit.path ?? [])].join(" / ") }} · v{{
              match.version
            }}
          </div>
          <DocumentTitle :title="doc.title" :first-title="content.firstTitle">
            <HighlightText :text="doc.title" :terms="terms" />
          </DocumentTitle>
          <MarkdownBody :content="content" />
        </article>
        <div v-else v-motion:document="keyOf(hit)">
          <Empty
            ><EmptyHeader
              ><EmptyMedia variant="icon"
                ><BookOpen v-if="hit.kind === 'book'" /><Folder v-else
              /></EmptyMedia>
              <EmptyTitle class="wrap-anywhere"
                ><HighlightText :text="match.title" :terms="terms"
              /></EmptyTitle>
              <EmptyDescription class="wrap-anywhere">{{
                hit.kind === "book"
                  ? book?.description || "暂无简介"
                  : [hit.bookName, ...(hit.path ?? [])].join(" / ")
              }}</EmptyDescription></EmptyHeader
            ></Empty
          >
        </div>
      </div>
    </ScrollArea>
  </section>
</template>
