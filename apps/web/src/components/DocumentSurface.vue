<script setup lang="ts">
import {
  computed,
  nextTick,
  onBeforeUnmount,
  onMounted,
  ref,
  useTemplateRef,
  watch,
} from "vue";
import { useResizeObserver, useMediaQuery } from "@vueuse/core";
import { vMotion } from "@/lib/motion";
import type { Position } from "@/editor/mode";
import {
  anchorTop,
  captureAnchor,
  previewLayout,
  sourceLayout,
  type ScrollAnchor,
} from "@/editor/scrollAnchor";
import DocumentOutline from "./DocumentOutline.vue";
import DocumentSidePanel from "./DocumentSidePanel.vue";
import DocumentTitle from "./DocumentTitle.vue";
import { ListTree } from "@lucide/vue";
import IconButton from "./IconButton.vue";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@/components/ui/sheet";
import { ScrollArea } from "@/components/ui/scroll-area";
import MarkdownBody from "./MarkdownBody.vue";
import { markdownFontSize } from "@/typography";
import type { render } from "@/workspace";
import type { ChapterContext } from "@/guideNavigation";
const props = withDefaults(
  defineProps<{
    title: string;
    body: string;
    content: ReturnType<typeof render>;
    chapters?: ChapterContext;
    zoom: number;
    // 对照与历史预览省略此项，避免为不可展开的桌面侧栏渲染完整目录。
    outline?: boolean;
    properties?: Record<string, string>;
    source?: boolean;
    position?: Pick<Position, "readingTop" | "viewportAnchor">;
    allowCopy?: boolean;
  }>(),
  { allowCopy: true, outline: undefined },
);
const area = useTemplateRef<InstanceType<typeof ScrollArea>>("area");
const reader = computed(() => area.value?.viewport);
const sourceText = useTemplateRef<HTMLElement>("sourceText");
const wide = useMediaQuery("(min-width: 1024px)");
const article = ref<HTMLElement>();
let anchors: HTMLElement[] = [];
const focus = ref("");
const mobileOutline = ref(false);
watch(wide, (desktop) => {
  if (desktop) mobileOutline.value = false;
});
const emit = defineEmits<{ preview: [] }>();
function remember() {
  if (props.position && reader.value?.clientHeight)
    props.position.readingTop = reader.value.scrollTop;
}
function layout(viewport: HTMLElement) {
  return sourceText.value
    ? sourceLayout(viewport, sourceText.value, props.content.blocks)
    : previewLayout(viewport);
}
onMounted(() => {
  if (reader.value && props.position) {
    const anchor = props.position.viewportAnchor;
    reader.value.scrollTop = anchor
      ? anchorTop(layout(reader.value), anchor)
      : props.position.readingTop;
  }
  indexHeadings();
});
onBeforeUnmount(() => {
  remember();
  // 阅读与编辑的标题和工具栏高度可能不同。切换前记录当前段落，显式跳转仍优先。
  if (props.position && reader.value?.clientHeight)
    props.position.viewportAnchor = captureAnchor(layout(reader.value));
});
// 两篇对照文档可能有相同的章节编号。仅在本栏收集定位点，正文变更时重建。
function indexHeadings() {
  anchors = Array.from(
    article.value?.querySelectorAll<HTMLElement>("[data-heading]") ?? [],
  );
  onScroll();
}
watch([() => props.content, () => props.source], indexHeadings, {
  flush: "post",
});
useResizeObserver(article, onScroll);

// 切换源码时读取旧排版的段落位置，显式的搜索和大纲定位在 nextTick 后优先。
let pendingAnchor: ScrollAnchor | undefined;
watch(
  () => props.source,
  () => {
    const el = reader.value;
    pendingAnchor = el?.clientHeight ? captureAnchor(layout(el)) : undefined;
  },
);
watch(
  () => props.source,
  () => {
    const el = reader.value;
    if (el && pendingAnchor) {
      el.scrollTop = anchorTop(layout(el), pendingAnchor);
      pendingAnchor = undefined;
      onScroll();
    }
  },
  { flush: "post" },
);
function locate(line: number) {
  const viewport = reader.value;
  if (!viewport) return;
  const block = props.content.blocks.find(
    (b) => b.start <= line && line <= b.end,
  );
  if (!block) {
    viewport.scrollTop = 0;
    return;
  }
  const target = viewport.querySelector<HTMLElement>(
    '[data-line="' + block.start + '"]',
  );
  if (!target) return;
  const code = target.querySelector("pre code");
  let top = target.getBoundingClientRect().top;
  if (code && block.code !== undefined) {
    // Markdown 的围栏行不在渲染后的代码行中。代码区保留换行，按实际行高定位。
    const fenced = /^ {0,3}(?:`{3,}|~{3,})/.test(
      props.body.split("\n", block.start)[block.start - 1],
    );
    const offset = Math.max(0, line - block.start - Number(fenced));
    const height = parseFloat(getComputedStyle(code).lineHeight);
    if (Number.isFinite(height))
      top = code.getBoundingClientRect().top + offset * height;
  }
  viewport.scrollTop += top - viewport.getBoundingClientRect().top - 40;
}
defineExpose({ locate, jump });
async function jump(id: string) {
  mobileOutline.value = false;
  emit("preview");

  await nextTick();
  const viewport = reader.value;
  const target = anchors.find((el) => el.dataset.heading === id);
  if (!viewport || !target) return;
  viewport.scrollTop +=
    target.getBoundingClientRect().top - viewport.getBoundingClientRect().top;
  focus.value = id;
}
function onScroll() {
  remember();
  if (props.source || !reader.value || !reader.value.clientHeight) return;
  // 按当前排版二分查找。异步图片、缩放和分栏都会改变标题高度，不能缓存旧坐标。
  const top = reader.value.getBoundingClientRect().top + 65;
  let lo = 0,
    hi = anchors.length;
  while (lo < hi) {
    const mid = Math.floor((lo + hi) / 2);
    if (anchors[mid].getBoundingClientRect().top <= top) lo = mid + 1;
    else hi = mid;
  }
  focus.value = anchors[lo - 1]?.dataset.heading ?? "";
}
</script>
<template>
  <div class="flex min-h-0 min-w-0 flex-1">
    <ScrollArea
      ref="area"
      :viewport-label="(source ? '文档源码 · ' : '文档正文 · ') + title"
      class="min-h-0 min-w-0 flex-1 overflow-hidden [&>[data-slot=scroll-area-viewport]]:overscroll-contain"
      @viewport-scroll="onScroll"
    >
      <article
        ref="article"
        v-motion:document.change="!!source"
        class="prose prose-neutral dark:prose-invert mx-auto max-w-4xl px-5 pt-6 pb-[25vh] wrap-anywhere md:px-7"
        :style="{ fontSize: markdownFontSize(zoom) }"
      >
        <div
          v-if="content.headings.length || properties"
          class="not-prose float-right ml-3 lg:hidden"
        >
          <IconButton
            :label="properties ? '打开大纲、评论和属性' : '打开文档大纲'"
            aria-haspopup="dialog"
            @click="mobileOutline = true"
            ><ListTree
          /></IconButton>
        </div>
        <DocumentTitle
          :title="title"
          :first-title="source ? undefined : content.firstTitle"
        />
        <pre
          v-if="source"
          ref="sourceText"
          class="overflow-visible whitespace-pre-wrap wrap-anywhere"
          >{{ body }}</pre>
        <MarkdownBody
          v-else
          :content="content"
          :allow-copy="allowCopy"
          :chapters="chapters"
        />
      </article>
    </ScrollArea>
    <DocumentSidePanel v-if="wide && outline !== undefined" :open="outline">
      <DocumentOutline
        :properties="properties"
        :headings="content.headings"
        :active="focus"
        @jump="jump($event.id)"
        ><template v-if="$slots.comments" #comments
          ><slot name="comments" /></template
      ></DocumentOutline>
    </DocumentSidePanel>
    <Sheet v-model:open="mobileOutline">
      <SheetContent>
        <SheetHeader
          ><SheetTitle>{{ properties ? "文档侧栏" : "文档大纲" }}</SheetTitle
          ><SheetDescription class="sr-only"
            >选择标题跳转到对应章节。</SheetDescription
          ></SheetHeader
        >
        <DocumentOutline
          mobile
          :properties="properties"
          :headings="content.headings"
          :active="focus"
          @jump="jump($event.id)"
          ><template v-if="$slots.comments" #comments
            ><slot name="comments" /></template
        ></DocumentOutline>
      </SheetContent>
    </Sheet>
  </div>
</template>
