<script setup lang="ts">
import {
  computed,
  ref,
  shallowRef,
  useTemplateRef,
  nextTick,
  watch,
  onMounted,
  onBeforeUnmount,
} from "vue";
import { useMediaQuery, useEventListener } from "@vueuse/core";
import { PenLine, CornerDownLeft, ListTree, Sparkles } from "@lucide/vue";
import { Button } from "@/components/ui/button";
import { defineAsyncPage } from "@/lib/asyncPage";
import { editorTarget } from "@/ai/target";
import type {
  AssistAction,
  Draft,
  DraftBridge,
  MergedDraft,
  EditorTarget,
} from "@/ai/types";
import { Input } from "@/components/ui/input";
import { Field, FieldError } from "@/components/ui/field";
import {
  Popover,
  PopoverAnchor,
  PopoverContent,
} from "@/components/ui/popover";
import {
  Command,
  CommandList,
  CommandItem,
  CommandGroup,
  CommandShortcut,
} from "@/components/ui/command";
import { ButtonGroup } from "@/components/ui/button-group";
import DocumentOutline from "@/components/DocumentOutline.vue";
import DocumentSidePanel from "@/components/DocumentSidePanel.vue";
import { ScrollArea } from "@/components/ui/scroll-area";
import DocumentTitle from "@/components/DocumentTitle.vue";
import { Separator } from "@/components/ui/separator";
import {
  Sheet,
  SheetHeader,
  SheetTitle,
  SheetDescription,
  SheetContent,
} from "@/components/ui/sheet";

import IconButton from "@/components/IconButton.vue";
import MarkdownBody from "@/components/MarkdownBody.vue";
import { markdownFontSize } from "@/typography";
import { extractTitle, type Content } from "@/workspace";
import { message } from "@/api";
import { toast } from "@/lib/feedback";
import { vMotion } from "@/lib/motion";
import type { Entry } from "@/library/model";
import { useMarkdown } from "./useMarkdown";
import {
  anchorTop,
  captureAnchor,
  editorLayout,
  previewLayout,
  type ScrollAnchor,
} from "./scrollAnchor";
import { selectionTools, type Action } from "./tools";
import type { Mode, Position } from "./mode";
import { reference } from "./reference";
import { uploadAsset } from "./assets";
import EditorBar from "./EditorBar.vue";
import FormatCodeButton from "./FormatCodeButton.vue";
import FindBar from "./FindBar.vue";
import InsertLink from "./InsertLink.vue";
const WritingAssistant = defineAsyncPage(
  () => import("@/ai/WritingAssistant.vue"),
);
const emit = defineEmits<{ refresh: [] }>();
const props = defineProps<{
  busy: boolean;
  stale: boolean;
  outline: boolean;
  properties?: Record<string, string>;
  book: string;
  documentId: string;
  entries: Entry[];
  zoom: number;
  position: Position;
  titleError: string;
  content: Content;
  assistant: DraftBridge;
  remoteChanged: boolean;
  compare: boolean;
  blocked: boolean;
}>();
const title = defineModel<string>("title", { required: true }),
  body = defineModel<string>("body", { required: true }),
  mode = defineModel<Mode>("mode", { required: true }),
  uploading = defineModel<boolean>("uploading", { required: true });
const controller = new AbortController();
const finding = ref(false),
  findBar = ref<InstanceType<typeof FindBar>>(),
  linkOpen = ref(false),
  internal = ref(false),
  label = ref("");
const titleField = ref<InstanceType<typeof Input>>(),
  renaming = ref(false),
  fileInput = ref<InstanceType<typeof Input>>();
const editorArea =
    useTemplateRef<InstanceType<typeof ScrollArea>>("editorArea"),
  previewArea = useTemplateRef<InstanceType<typeof ScrollArea>>("previewArea"),
  left = computed(() => editorArea.value?.viewport),
  right = computed(() => previewArea.value?.viewport),
  mobileOutline = ref(false);
const wide = useMediaQuery("(min-width:1024px)");
watch([wide, mode], ([desktop, next]) => {
  if (desktop && next !== "split") mobileOutline.value = false;
});
const locked = computed(() => props.busy || uploading.value);
const request = shallowRef<{ action: AssistAction; target: EditorTarget }>();
const minimized = ref(false);
const lastApplied = shallowRef<{ draft: MergedDraft; original: Draft }>();
const undoReady = computed(
  () => !!lastApplied.value && props.assistant.matches(lastApplied.value.draft),
);
const assistantPanel =
  useTemplateRef<InstanceType<typeof WritingAssistant>>("assistantPanel");
function undoAssistant() {
  const last = lastApplied.value;
  if (!last || !undoReady.value) return false;
  void props.assistant
    .revert(last.draft, last.original)
    .then(() => {
      if (!controller.signal.aborted) {
        lastApplied.value = undefined;
        toast.success("已撤销采纳，恢复为新的草稿版本");
      }
    })
    .catch((e) => {
      if (!controller.signal.aborted) toast.error(message(e));
    });
  return true;
}
function capture() {
  return editorTarget(view.value!, body.value, props.content.headings);
}
async function assist(action?: AssistAction) {
  if (!action && request.value) {
    if (assistantPanel.value?.requestClose) assistantPanel.value.requestClose();
    else closeAssistant();
    return;
  }
  hide();
  // 斜杠命令先从正文移除，等父级收下该次编辑后再捕获光标与原文。
  await nextTick();
  if (!view.value || locked.value || props.stale || props.blocked) return;
  if (props.remoteChanged) return toast.error("共享稿已更新，请先重新加载。");
  const target = capture();
  minimized.value = false;
  request.value = {
    action:
      action ??
      (target.selection ? "rewrite" : body.value ? "format" : "generate"),
    target,
  };
}
function closeAssistant() {
  request.value = undefined;
  minimized.value = false;
  void nextTick(() => view.value?.focus());
}
function adopted(draft: MergedDraft, original: Draft) {
  lastApplied.value = { draft, original };
  closeAssistant();
  toast.success("已保存草稿，可点击撤销恢复上一版");
}
watch(
  () => [props.blocked, props.stale],
  () => {
    if (props.blocked || props.stale) {
      request.value = undefined;
      lastApplied.value = undefined;
    }
  },
);
watch(mode, (next) => {
  if (next === "preview") request.value = undefined;
});
// 在 useMarkdown 注册的卸载钩子销毁编辑器之前读取最后一次布局。
onBeforeUnmount(() => {
  props.position.viewportAnchor = currentAnchor(mode.value);
  controller.abort();
});
const {
  view,
  codeContext,
  formatting,
  canUndo,
  canRedo,
  level,
  line,
  command,
  jump,
  insert,
  floating,
  selected,
  options,
  hide,
} = useMarkdown(
  body,
  mode,
  locked,
  props.position,
  extra,
  upload,
  () => props.stale,
  undoAssistant,
);
const active = computed(
  () => props.content.headings.findLast((h) => h.line <= line.value)?.id,
);
function finishTitle(event: KeyboardEvent) {
  if (event.isComposing || event.keyCode === 229) return;
  event.preventDefault();
  if (title.value.trim()) view.value?.focus();
}
async function changeTitle() {
  renaming.value = true;
  await nextTick();
  titleField.value?.$el.focus();
  titleField.value?.$el.select();
}
watch(
  () => props.titleError,
  (error) => {
    if (error) void changeTitle();
  },
);
function extra(id: Action) {
  const cm = view.value;
  if (!cm || locked.value) return;
  if (id === "rename") return void changeTitle();
  if (id === "aiContinue") return void assist("continue");
  if (id === "aiOutline") return void assist("outline");
  if (id === "aiRewrite") return void assist("rewrite");
  if (id === "find") {
    if (finding.value) findBar.value?.focus();
    else finding.value = true;
    return;
  }
  if (id === "link" || id === "docLink") {
    const { from, to } = cm.state.selection.main;
    label.value = cm.state.sliceDoc(from, to);
    internal.value = id === "docLink";
    linkOpen.value = true;
  }
  if (id === "extract") {
    const extracted = extractTitle(body.value);
    if (!extracted) {
      toast.error("正文中没有可提取的一级标题，或标题超过 255 字。");
      cm.focus();
      return;
    }
    title.value = extracted.title;
    cm.dispatch({
      changes: { from: 0, to: cm.state.doc.length, insert: extracted.body },
      selection: { anchor: 0 },
      userEvent: "input.extract",
    });
    cm.focus();
  }
  if (id === "image" || id === "attach") {
    if (props.stale) return toast.error("请重新加载文集后再上传。");
    const field = fileInput.value?.$el as HTMLInputElement;
    field.value = "";
    field.accept = id === "image" ? "image/png,image/jpeg,image/gif" : "";
    field.click();
  }
}
async function upload(file?: File) {
  if (!file || locked.value) return;
  if (props.stale) return toast.error("请重新加载文集后再上传。");
  uploading.value = true;
  try {
    const text = await uploadAsset(
      "/books/" + props.book + "/nodes/" + props.documentId,
      file,
      controller.signal,
    );
    if (!controller.signal.aborted) insert(text);
  } catch (e) {
    if (!controller.signal.aborted) toast.error(message(e));
  } finally {
    if (!controller.signal.aborted) uploading.value = false;
  }
}
function follow(n: number) {
  revision++;
  mobileOutline.value = false;
  if (mode.value === "preview")
    right.value?.querySelector('[data-line="' + n + '"]')?.scrollIntoView();
  else jump(n);
}
// 只缓存预览节点，缩放、折行或图片加载后重新测量实际位置。
const previewNodes = computed(() =>
  props.content.blocks.length
    ? right.value?.querySelectorAll<HTMLElement>("[data-line]")
    : undefined,
);
function layout(area: HTMLElement) {
  if (area === right.value) return previewLayout(area, previewNodes.value);
  if (area === left.value && view.value)
    return editorLayout(area, view.value, props.content.blocks);
}
let lastWasPreview = false;
let revision = 0;
function currentAnchor(from: Mode) {
  const preview = from === "preview" || (from === "split" && lastWasPreview);
  const area = preview ? right.value : left.value;
  const map = area?.clientHeight && layout(area);
  return map ? captureAnchor(map) : undefined;
}
const syncedTop = new WeakMap<HTMLElement, number>();
function place(area: HTMLElement, top: number) {
  const before = area.scrollTop;
  area.scrollTop = top;
  // 仅忽略同步产生的回调，不能误吞下一次手动滚动。
  if (area.scrollTop !== before) syncedTop.set(area, area.scrollTop);
}
function scrolled(source?: HTMLElement) {
  if (!source?.clientHeight) return;
  hide();
  if (source === left.value) props.position.top = source.scrollTop;
  else props.position.previewTop = source.scrollTop;
  const synced = syncedTop.get(source) === source.scrollTop;
  syncedTop.delete(source);
  if (synced) return;
  revision++;
  lastWasPreview = source === right.value;
  if (mode.value !== "split") return;
  const target = lastWasPreview ? left.value : right.value;
  const from = layout(source);
  const to = target && layout(target);
  if (from && to) place(to.area, anchorTop(to, captureAnchor(from)));
}
function restore(next: Mode, anchor?: ScrollAnchor) {
  const editor = left.value;
  const preview = right.value;
  const cm = view.value;
  if (next !== "preview" && editor && cm) {
    const offset = () =>
      anchor
        ? anchorTop(editorLayout(editor, cm, props.content.blocks), anchor)
        : props.position.top || props.position.readingTop;
    place(editor, offset());
    // 分栏会改变行宽，CodeMirror 实测后再校准一次。新滚动、跳转或输入优先。
    const token = revision;
    const expected = editor.scrollTop;
    const state = cm.state;
    cm.requestMeasure({
      key: editor,
      read: () =>
        !controller.signal.aborted &&
        revision === token &&
        editor.scrollTop === expected &&
        cm.state.doc === state.doc &&
        cm.state.selection.eq(state.selection)
          ? offset()
          : undefined,
      write: (top) => {
        if (top !== undefined) place(editor, top);
      },
    });
  }
  if ((next === "preview" || next === "split") && preview)
    place(
      preview,
      anchor
        ? anchorTop(previewLayout(preview, previewNodes.value), anchor)
        : props.position.previewTop,
    );
}
watch(
  mode,
  async (next, previous) => {
    // 在编辑器重配、预览卸载之前取锚点。切换只移动视口，不抢焦点或修改原选区。
    const token = ++revision;
    const anchor = currentAnchor(previous);
    lastWasPreview = previous === "preview";
    finding.value = false;
    await nextTick();
    if (token === revision && !controller.signal.aborted) restore(next, anchor);
  },
  { flush: "sync" },
);
onMounted(() => restore(mode.value, props.position.viewportAnchor));
useEventListener(window, "resize", hide);
</script>
<template>
  <template v-if="mode !== 'preview'">
    <EditorBar
      :code-context="codeContext"
      :formatting="formatting"
      :assistant-open="!!request && !minimized"
      :assistant-undo="undoReady"
      @assist="assist()"
      :disabled="locked"
      :stale="stale"
      :undo="canUndo"
      :redo="canRedo"
      :level="level"
      :show-outline="!wide || mode === 'split'"
      @run="command"
      @outline="mobileOutline = true"
    />
    <FindBar
      v-if="view && finding"
      ref="findBar"
      :view="view"
      :body="body"
      :disabled="locked"
      @close="
        finding = false;
        view?.focus();
      "
    />
    <Input
      ref="fileInput"
      class="hidden"
      type="file"
      aria-label="选择图片或附件"
      @change="upload(($event.target as HTMLInputElement).files?.[0])"
    />
  </template>
  <div class="flex min-h-0 min-w-0 flex-1">
    <div
      v-motion:document.change="mode"
      class="flex min-h-0 min-w-0 flex-1 max-md:flex-col"
      :style="{ fontSize: markdownFontSize(zoom) }"
    >
      <ScrollArea
        ref="editorArea"
        v-show="mode !== 'preview'"
        viewport-label="文档编辑"
        class="min-h-0 min-w-0 flex-1 overflow-hidden [&>[data-slot=scroll-area-viewport]]:overscroll-contain"
        @viewport-scroll="scrolled(left)"
      >
        <div class="mx-auto max-w-4xl px-5 pt-6 pb-[25vh] md:px-7">
          <div
            v-if="
              renaming ||
              titleError ||
              !content.firstTitle ||
              content.firstTitle !== title.trim()
            "
            class="flex min-w-0 items-start gap-2"
            :class="content.firstTitle ? 'mb-3' : 'mb-[1em]'"
          >
            <Field v-if="renaming || titleError" :data-invalid="!!titleError">
              <Input
                v-model="title"
                ref="titleField"
                aria-label="文档标题"
                :aria-invalid="!!titleError"
                :aria-describedby="
                  titleError ? 'document-title-error' : undefined
                "
                required
                maxlength="255"
                :disabled="locked"
                @blur="renaming = !title.trim()"
                @keydown.enter="finishTitle"
              />
              <FieldError v-if="titleError" id="document-title-error">{{
                titleError
              }}</FieldError>
            </Field>
            <template v-else>
              <div
                class="prose prose-neutral dark:prose-invert min-w-0 max-w-none wrap-anywhere [&>*:last-child]:mb-0"
                :style="{ fontSize: 'inherit' }"
              >
                <DocumentTitle :title="title" :first-title="content.firstTitle">
                  <span @dblclick="changeTitle">{{ title }}</span>
                </DocumentTitle>
              </div>
              <IconButton
                label="修改文档标题"
                :disabled="locked"
                @click="changeTitle"
                ><PenLine /></IconButton
            ></template>
          </div>
          <!-- 空文档的起草入口不占用正文流，首个字符输入后光标仍在原行。 -->
          <div class="relative">
            <Button
              v-if="!body && !request && !stale"
              type="button"
              variant="ghost"
              size="sm"
              class="absolute top-10 left-0 z-1"
              :disabled="locked"
              @click="assist('generate')"
              ><Sparkles class="text-primary" />用 AI 起草</Button
            >
            <div
              ref="editorRoot"
              class="min-h-52"
              @click.self="view?.focus()"
            />
          </div>
        </div>
      </ScrollArea>
      <template v-if="mode === 'split'"
        ><Separator orientation="vertical" class="max-md:hidden" /><Separator
          class="md:hidden"
      /></template>
      <ScrollArea
        ref="previewArea"
        v-if="mode === 'split' || mode === 'preview'"
        viewport-label="文档预览"
        class="min-h-0 min-w-0 flex-1 overflow-hidden [&>[data-slot=scroll-area-viewport]]:overscroll-contain"
        @viewport-scroll="scrolled(right)"
      >
        <article
          class="prose prose-neutral dark:prose-invert mx-auto max-w-4xl px-5 pt-6 pb-[25vh] wrap-anywhere md:px-7"
          :style="{ fontSize: 'inherit' }"
        >
          <div
            v-if="!wide && mode === 'preview'"
            class="not-prose float-right ml-3"
          >
            <IconButton
              label="打开大纲、评论和属性"
              aria-haspopup="dialog"
              @click="mobileOutline = true"
              ><ListTree
            /></IconButton>
          </div>
          <DocumentTitle :title="title" :first-title="content.firstTitle" />
          <MarkdownBody
            :content="content"
            :chapters="{ currentId: documentId, items: entries, bookId: book }"
          />
        </article>
      </ScrollArea>
    </div>
    <DocumentSidePanel
      v-if="wide && mode !== 'split'"
      :open="outline && (!request || minimized)"
    >
      <DocumentOutline
        :properties="properties"
        :headings="content.headings"
        :active="active"
        @jump="follow($event.line)"
        ><template v-if="$slots.comments" #comments
          ><slot name="comments" /></template
      ></DocumentOutline>
    </DocumentSidePanel>
    <WritingAssistant
      v-if="request"
      ref="assistantPanel"
      :book-id="book"
      :node-id="documentId"
      :title="title"
      :start="request"
      :bridge="assistant"
      :capture="capture"
      :force-drawer="!wide || mode === 'split' || compare"
      :remote-changed="remoteChanged"
      :locked="locked"
      @minimize="minimized = $event"
      @close="closeAssistant"
      @adopted="adopted"
      @refresh="emit('refresh')"
    />
  </div>
  <Sheet v-model:open="mobileOutline"
    ><SheetContent
      ><SheetHeader
        ><SheetTitle>文档侧栏</SheetTitle
        ><SheetDescription class="sr-only"
          >查看大纲、评论和文档属性。</SheetDescription
        ></SheetHeader
      >
      <DocumentOutline
        mobile
        :properties="properties"
        :headings="content.headings"
        :active="active"
        @jump="follow($event.line)"
        ><template v-if="$slots.comments" #comments
          ><slot name="comments" /></template
      ></DocumentOutline> </SheetContent
  ></Sheet>
  <InsertLink
    :open="linkOpen"
    :internal="internal"
    :unavailable="locked || (internal && stale)"
    :selected="label"
    :book="book"
    :entries="entries"
    @close="linkOpen = false"
    @closed="view?.focus()"
    @insert="
      (name, url) => {
        linkOpen = false;
        insert(reference(name, url));
      }
    "
  />
  <Popover
    :open="
      !!floating &&
      (!floating.slash || options.length > 0) &&
      !locked &&
      !finding &&
      !linkOpen
    "
    @update:open="!$event && hide()"
  >
    <PopoverAnchor :reference="floating?.anchor" class="hidden" />
    <PopoverContent
      :side="floating?.slash ? 'bottom' : 'top'"
      align="start"
      :collision-padding="8"
      class="w-auto p-1"
      @open-auto-focus.prevent
      @close-auto-focus.prevent
      @mousedown.prevent
    >
      <Command
        v-if="floating?.slash"
        class="w-52"
        keep-focus-on-value-change
        :model-value="options[selected]?.id"
      >
        <CommandList
          aria-label="斜杠命令"
          class="max-h-[min(300px,calc(var(--reka-popover-content-available-height)-1rem))]"
          ><CommandGroup>
            <CommandItem
              v-for="(t, i) in options"
              :key="t.id"
              :aria-label="t.name"
              :data-command-index="i"
              :value="t.id"
              @pointermove="selected = i"
              @select="command(t.id)"
            >
              <component :is="t.icon" />{{ t.name }}
              <CommandShortcut v-if="selected === i"
                ><CornerDownLeft
              /></CommandShortcut>
            </CommandItem> </CommandGroup></CommandList
      ></Command>
      <div
        v-else
        class="flex max-w-[calc(100vw-2rem)] flex-wrap items-center gap-1"
      >
        <FormatCodeButton
          v-if="codeContext"
          :block="codeContext === 'block'"
          :busy="formatting"
          :disabled="locked"
          @run="command('formatCode')"
        />
        <ButtonGroup v-if="codeContext !== 'block'" aria-label="选区格式">
          <IconButton
            v-for="t in selectionTools"
            :key="t.id"
            :label="t.name"
            @click="command(t.id)"
            ><component :is="t.icon"
          /></IconButton>
        </ButtonGroup>
      </div>
    </PopoverContent>
  </Popover>
</template>
