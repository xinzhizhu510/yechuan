<script setup lang="ts">
import {
  computed,
  onMounted,
  onScopeDispose,
  ref,
  shallowRef,
  watch,
} from "vue";
import { Copy, Download, FileDown, Paperclip, PanelRight } from "@lucide/vue";
import { toast } from "@/lib/feedback";
import { vMotion } from "@/lib/motion";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
  DropdownMenuItem,
} from "@/components/ui/dropdown-menu";
import WorkspacePreferences from "@/components/WorkspacePreferences.vue";
import { useOutlinePreference } from "@/composables/useWorkspacePreferences";
import WorkspaceTrigger from "@/components/WorkspaceTrigger.vue";
import { Separator } from "@/components/ui/separator";
import BrandMark from "@/components/BrandMark.vue";
import DocumentSurface from "@/components/DocumentSurface.vue";
import IconButton from "@/components/IconButton.vue";
import { render } from "@/workspace";
import { ApiError, message } from "@/api";
import { fileName, type SharedDocument, type SharedTree } from "./model";
import { guestApi } from "./api";

const props = defineProps<{ doc: SharedDocument; tree: SharedTree }>();
const emit = defineEmits<{
  select: [nodeId: string];
  fail: [error: unknown];
  reload: [];
}>();
const container = ref<HTMLElement>();
const outline = useOutlinePreference();
const surface = ref<InstanceType<typeof DocumentSurface>>();
const files = shallowRef<{ id: string; name: string }[]>([]);
const downloading = ref(false);
const copying = ref(false);
const request = new AbortController();
const { signal } = request;
const previews: string[] = [];
// 定时复核会替换目录对象。可跳转文档不变时复用集合，避免重复解析长文及高亮代码。
const linkedDocuments = computed<ReadonlySet<string>>((previous) => {
  const ids = props.tree.items.filter((i) => i.kind === "doc").map((i) => i.id);
  if (
    previous &&
    previous.size === ids.length &&
    ids.every((id) => previous.has(id))
  )
    return previous;
  return new Set(ids);
});
const allowDownload = computed(() => props.tree.allowDownload);
const content = computed(() =>
  render(props.doc.body, {
    documents: linkedDocuments.value,
    allowDownload: allowDownload.value,
  }),
);
function fileError(e: unknown) {
  if (signal.aborted) return;
  if (e instanceof ApiError && e.status === 409) emit("reload");
  else if (e instanceof ApiError && [401, 403].includes(e.status))
    emit("fail", e);
  else {
    if (e instanceof ApiError && e.status === 404) emit("reload");
    toast.error(message(e));
  }
}
function file(id: string) {
  return guestApi.file(props.tree.accessToken, props.doc, id, signal);
}
async function download(id = "", name = "") {
  if (
    downloading.value ||
    !(id ? props.tree.allowDownload : props.tree.allowExport)
  )
    return;
  downloading.value = true;
  try {
    const { blob, disposition } = await file(id);
    if (
      signal.aborted ||
      !(id ? props.tree.allowDownload : props.tree.allowExport)
    )
      return;
    const a = document.createElement("a");
    a.download = fileName(disposition, name || props.doc.title + ".md");
    a.href = URL.createObjectURL(blob);
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 1000);
    toast.success(id ? "正在下载附件" : "正在下载 Markdown 文件");
  } catch (e) {
    fileError(e);
  } finally {
    downloading.value = false;
  }
}

function follow(e: MouseEvent) {
  const link = e.target instanceof Element ? e.target.closest("a") : null;
  if (!link) return;
  const { guestFile, guestDoc, guestHeading } = link.dataset;
  if (!guestFile && !guestDoc && !guestHeading) return;
  e.preventDefault();
  if (guestFile) void download(guestFile, link.textContent ?? "");
  if (guestDoc) emit("select", guestDoc);
  if (guestHeading) void surface.value?.jump(guestHeading);
}
async function copy() {
  if (!props.tree.allowCopy || copying.value) return;
  copying.value = true;
  try {
    const text = container.value?.querySelector("article")?.innerText;
    if (!text) return toast.error("暂无可复制的正文。");
    await navigator.clipboard.writeText(text);
    if (!signal.aborted && props.tree.allowCopy) toast.success("正文已复制");
  } catch {
    if (!signal.aborted && props.tree.allowCopy)
      toast.error("复制失败，请手动选择正文。");
  } finally {
    copying.value = false;
  }
}
function protect(e: Event) {
  if (!props.tree.allowCopy) e.preventDefault();
}
let imageRequest: AbortController | undefined;
function releaseImages() {
  imageRequest?.abort();
  for (const src of previews.splice(0)) URL.revokeObjectURL(src);
}
async function loadImages() {
  releaseImages();
  const root = container.value;
  if (!root) return;
  imageRequest = new AbortController();
  const { signal: imageSignal } = imageRequest;
  const resources = new Map<string, string>();
  for (const a of root.querySelectorAll<HTMLAnchorElement>(
    "a[data-guest-file]",
  )) {
    resources.set(a.dataset.guestFile!, a.textContent || "附件");
  }
  const images = new Map<string, HTMLImageElement[]>();
  for (const img of root.querySelectorAll<HTMLImageElement>(
    "img[data-guest-image]",
  )) {
    const id = img.dataset.guestImage!;
    const group = images.get(id) ?? [];
    group.push(img);
    images.set(id, group);
    if (!resources.has(id)) resources.set(id, img.alt || "图片");
  }
  files.value = Array.from(resources, ([id, name]) => ({ id, name }));
  // 相同图片只读一次，限制并行请求。切换文档和失权时释放本页所有临时资源。
  const queue = images.entries();
  let checking = false;
  async function load() {
    for (const [id, elements] of queue) {
      if (imageSignal.aborted) return;
      try {
        const { blob } = await guestApi.file(
          props.tree.accessToken,
          props.doc,
          id,
          imageSignal,
        );
        if (imageSignal.aborted) return;
        if (!["image/png", "image/jpeg", "image/gif"].includes(blob.type))
          continue;
        const src = URL.createObjectURL(blob);
        previews.push(src);
        for (const img of elements) img.src = src;
      } catch (e) {
        if (imageSignal.aborted) return;
        if (e instanceof ApiError && [401, 409].includes(e.status)) {
          fileError(e);
          return;
        }
        // 单个附件失效不代表整个分享失权，由目录复核决定是否撤下当前正文。
        if (
          !checking &&
          e instanceof ApiError &&
          [403, 404].includes(e.status)
        ) {
          checking = true;
          emit("reload");
        }
        for (const img of elements)
          img.alt = (img.alt || "图片") + "（无法预览）";
      }
    }
  }
  await Promise.all([load(), load(), load()]);
}
onMounted(loadImages);
// 可跳转文档或下载权限变化会重新渲染正文，旧图片及其请求不能沿用。
watch(content, loadImages, { flush: "post" });
onScopeDispose(() => {
  request.abort();
  releaseImages();
});
</script>
<template>
  <header class="flex h-14 min-w-0 shrink-0 items-center gap-2 px-3 md:px-5">
    <BrandMark v-if="tree.single" /><WorkspaceTrigger
      v-else
      label="切换分享目录"
    />
    <Separator orientation="vertical" class="max-h-5" />
    <span class="min-w-0 truncate text-sm text-muted-foreground">{{
      tree.single ? "分享阅读" : doc.title
    }}</span>
    <Badge variant="secondary" class="max-sm:hidden"
      >{{ tree.fixed ? "固定版本" : "最新发布" }} · v{{ doc.version }}</Badge
    >
    <div class="ml-auto flex shrink-0 items-center gap-1">
      <WorkspacePreferences :hide-sidebar="tree.single" />
      <IconButton
        :disabled="!content.headings.length"
        class="max-lg:hidden"
        :label="outline ? '收起大纲' : '展开大纲'"
        :aria-expanded="!!content.headings.length && outline"
        @click="outline = !outline"
        ><PanelRight
      /></IconButton>
      <IconButton
        v-if="tree.allowCopy"
        label="复制正文"
        :disabled="copying"
        @click="copy"
        ><Copy
      /></IconButton>
      <DropdownMenu v-if="tree.allowDownload">
        <DropdownMenuTrigger as-child
          ><Button
            variant="ghost"
            size="icon-sm"
            aria-label="下载附件"
            title="下载附件"
            :disabled="downloading || !files.length"
            ><Paperclip /></Button
        ></DropdownMenuTrigger>
        <DropdownMenuContent align="end" class="max-w-64">
          <DropdownMenuItem
            v-for="item in files"
            :key="item.id"
            @select="download(item.id, item.name)"
            ><Download /><span class="truncate">{{
              item.name
            }}</span></DropdownMenuItem
          >
        </DropdownMenuContent>
      </DropdownMenu>
      <Button
        v-if="tree.allowExport"
        size="sm"
        variant="outline"
        aria-label="导出 Markdown"
        title="导出 Markdown"
        @click="download()"
        :disabled="downloading"
        ><FileDown /><span class="max-sm:hidden">导出 Markdown</span></Button
      >
    </div>
  </header>
  <Separator />
  <div
    ref="container"
    v-motion:document
    class="flex min-h-0 min-w-0 flex-1"
    :class="{ 'select-none': !tree.allowCopy }"
    @click="follow"
    @copy="protect"
    @cut="protect"
    @dragstart="protect"
    @contextmenu="protect"
  >
    <DocumentSurface
      ref="surface"
      :title="doc.title"
      :body="doc.body"
      :content="content"
      :chapters="{ currentId: doc.id, items: tree.items }"
      :zoom="100"
      :allow-copy="tree.allowCopy"
      :outline="outline && !!content.headings.length"
    />
  </div>
</template>
