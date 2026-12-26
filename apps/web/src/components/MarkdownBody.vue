<script setup lang="ts">
import { computed, defineAsyncComponent, shallowRef, ref, watch } from "vue";
import { Expand } from "@lucide/vue";
import { toast } from "@/lib/feedback";
import { vMarkdownScroll } from "@/lib/markdownScroll";
import { blockGap } from "@/typography";
import IconButton from "./IconButton.vue";
import MarkdownCode from "./MarkdownCode.vue";
import GuideNavigation from "./GuideNavigation.vue";
import { chapterNavigation, type ChapterContext } from "@/guideNavigation";
import type { Content } from "@/workspace";
const props = withDefaults(
  defineProps<{
    content: Content;
    allowCopy?: boolean;
    chapters?: ChapterContext;
  }>(),
  {
    allowCopy: true,
  },
);
const navigation = computed(() =>
  chapterNavigation(props.content.guide, props.chapters),
);
// 导航组件自带分隔线。只有末段确实升级为导航时才合并它紧邻的横线。
const visibleBlocks = computed(() => {
  const blocks = props.content.blocks;
  return navigation.value && blocks.at(-2)?.thematicBreak
    ? blocks.toSpliced(-2, 1)
    : blocks;
});
const ImagePreview = defineAsyncComponent(() => import("./ImagePreview.vue"));
const body = ref<HTMLElement>();
const copying = ref(false);
const gallery = shallowRef<{ src: string; alt: string }[]>([]);
const index = ref(0);
const preview = ref(false);
watch(
  () => props.content,
  () => {
    // 正文或授权范围变化后立即卸下旧图，Blob 仍由读取资源的页面释放。
    preview.value = false;
    gallery.value = [];
  },
);
async function copy(text: string) {
  if (!props.allowCopy || copying.value) return;
  copying.value = true;
  const source = props.content;
  try {
    await navigator.clipboard.writeText(text);
    if (source === props.content) toast.success("代码已复制");
  } catch {
    if (source === props.content) toast.error("复制失败，请手动选择代码。");
  } finally {
    copying.value = false;
  }
}
function previewBlock(line: number) {
  const block = body.value?.querySelector('[data-line="' + line + '"]');
  showImage(block?.querySelector("img"));
}
function showImage(target: HTMLImageElement | null | undefined) {
  // 只使用已由当前页面授权并加载完成的图片，分享访客不会回退到团队资源地址。
  const images = Array.from(
    body.value?.querySelectorAll<HTMLImageElement>("img[src]") ?? [],
  ).filter((image) => image.complete && image.naturalWidth > 0);
  const selected = target ? images.indexOf(target) : -1;
  if (selected < 0) return toast.error("图片尚未加载成功，请稍后重试。");
  gallery.value = images.map((image) => ({
    src: image.currentSrc || image.src,
    alt: image.alt,
  }));
  index.value = selected;
  preview.value = true;
}
function follow(event: MouseEvent) {
  const target = event.target;
  if (!(target instanceof Element)) return;
  const link = target.closest("a");
  if (!link && target instanceof HTMLImageElement) showImage(target);
  // 仅在当前正文内解析章节锚点，不能让浏览器把它当作工作区路由。
  const href = link?.getAttribute("href");
  if (
    href &&
    /^#heading-\d+$/.test(href) &&
    !link?.hasAttribute("data-guest-heading")
  ) {
    event.preventDefault();
    body.value
      ?.querySelector('[data-heading="' + href.slice(1) + '"]')
      ?.scrollIntoView({ block: "start" });
  }
}
</script>
<template>
  <div ref="body" class="min-w-0" @click="follow">
    <div
      v-for="(block, index) in visibleBlocks"
      :key="block.start"
      :data-line="block.start"
      :data-md-gap="
        index && !(navigation && index === visibleBlocks.length - 1)
          ? blockGap(visibleBlocks[index - 1].headingLevel, block.headingLevel)
          : undefined
      "
      class="flow-root min-w-0 wrap-anywhere"
    >
      <div
        v-if="block.html.includes('<img ')"
        class="not-prose float-right ml-2"
      >
        <IconButton label="预览图片" @click="previewBlock(block.start)"
          ><Expand
        /></IconButton>
      </div>
      <GuideNavigation
        v-if="navigation && index === visibleBlocks.length - 1"
        :links="navigation"
      />
      <MarkdownCode
        v-else-if="block.code !== undefined"
        :block="block"
        :allow-copy="allowCopy"
        :copying="copying"
        @copy="copy"
        @expand="previewBlock(block.start)"
      />
      <div
        v-else
        v-markdown-scroll="block.html"
        class="md-block"
        v-html="block.html"
      />
    </div>
  </div>
  <ImagePreview
    v-if="gallery.length"
    v-model:open="preview"
    :images="gallery"
    :initial="index"
    @closed="gallery = []"
  />
</template>
