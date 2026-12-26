<script setup lang="ts">
import { computed, ref, nextTick, watch, useTemplateRef } from "vue";
import { createReusableTemplate } from "@vueuse/core";
import {
  Sparkles,
  X,
  Minimize2,
  Maximize2,
  PanelRightClose,
  Square,
  ArrowLeft,
  Check,
  Send,
  RotateCw,
  Columns2,
} from "@lucide/vue";
import { toast } from "@/lib/feedback";
import ActionLabel from "@/components/ActionLabel.vue";
import { vMotion } from "@/lib/motion";
import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetTitle,
  SheetDescription,
  SheetHeader,
} from "@/components/ui/sheet";
import {
  AlertDialog,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogDescription,
  AlertDialogCancel,
  AlertDialogFooter,
  AlertDialogAction,
} from "@/components/ui/alert-dialog";
import { ScrollArea } from "@/components/ui/scroll-area";
import { Separator } from "@/components/ui/separator";
import { Spinner } from "@/components/ui/spinner";
import { FieldDescription } from "@/components/ui/field";
import IconButton from "@/components/IconButton.vue";
import PageSkeleton from "@/components/PageSkeleton.vue";
import LoadError from "@/components/LoadError.vue";
import DialogLayout from "@/components/DialogLayout.vue";
import DialogBody from "@/components/DialogBody.vue";
import PromptFields from "./PromptFields.vue";
import SendPreview from "./SendPreview.vue";
import SuggestionView from "./SuggestionView.vue";
import DraftCompare from "./DraftCompare.vue";
import { useAssistant, type AssistantProps } from "./useAssistant";
import { displayDraft } from "./model";
import { actionNames, type Draft, type MergedDraft } from "./types";

const props = defineProps<AssistantProps>();
const emit = defineEmits<{
  close: [];
  adopted: [draft: MergedDraft, original: Draft];
  refresh: [];
  minimize: [value: boolean];
}>();
const [DefinePanel, Panel] = createReusableTemplate();
const {
  form,
  stage,
  status,
  loadError,
  stale,
  fieldError,
  unconfirmed,
  wide,
  drawer,
  outdated,
  versionConflict,
  busy,
  history,
  pending,
  result,
  choice,
  plan,
  text,
  bytes,
  target,
  stop,
  load,
  chooseAction,
  selectTarget,
  preview,
  generate,
  show,
  revise,
  compare,
  apply,
  back,
} = useAssistant(
  props,
  (draft, original) => emit("adopted", draft, original),
  () => {
    toast.error("文档或权限已变化，请重新加载。");
    emit("close");
    emit("refresh");
  },
);
const confirmClose = ref(false);
const hidden = ref(false);
const viewport = useTemplateRef<InstanceType<typeof ScrollArea>>("viewport");
watch(fieldError, (issue) => {
  if (issue)
    void nextTick(() =>
      viewport.value?.viewport
        ?.querySelector<HTMLElement>('[aria-invalid="true"]')
        ?.focus(),
    );
});
const stageNames = {
  input: "AI 助手",
  preview: "核对发送内容",
  writing: "正在生成",
  result: "查看建议",
  compare: "核对草稿",
};
const heading = computed(() =>
  stage.value === "preview" && pending.value?.preview.local
    ? "核对整理范围"
    : stageNames[stage.value],
);
const comparisonSource = computed(() =>
  result.value
    ? displayDraft(result.value.original, result.value.preview)
    : undefined,
);
const disabled = computed(() => !!busy.value || props.locked);
function minimize(value: boolean) {
  hidden.value = value;
  emit("minimize", value);
}
function requestClose() {
  if (hidden.value) return minimize(false);
  if (busy.value === "apply") return;
  if (history.value.length) confirmClose.value = true;
  else emit("close");
}
function refreshDraft() {
  stop();
  emit("refresh");
  emit("close");
}
watch(
  () => props.start,
  () => minimize(false),
);
watch([stage, result], async () => {
  await nextTick();
  if (viewport.value?.viewport) viewport.value.viewport.scrollTop = 0;
});
watch(text, async () => {
  const area = viewport.value?.viewport;
  if (!area || area.scrollHeight - area.scrollTop - area.clientHeight > 64)
    return;
  await nextTick();
  area.scrollTop = area.scrollHeight;
});
defineExpose({ requestClose });
</script>
<template>
  <DefinePanel>
    <div class="flex min-h-0 min-w-0 flex-1 flex-col">
      <header
        class="flex shrink-0 items-center gap-2 px-4 py-3"
        :class="drawer ? 'pr-11' : ''"
      >
        <Sparkles class="size-4 shrink-0 text-primary" />
        <div class="min-w-0 flex-1">
          <h2 class="truncate text-sm font-semibold">{{ heading }}</h2>
          <p class="truncate text-xs text-muted-foreground" :title="title">
            {{ title }}
          </p>
        </div>
        <IconButton
          v-if="!forceDrawer && stage !== 'compare'"
          :label="wide ? '停靠到编辑器' : '展开助手'"
          @click="wide = !wide"
          ><Minimize2 v-if="wide" /><Maximize2 v-else
        /></IconButton>
        <IconButton
          v-if="drawer"
          label="暂时收起助手"
          :disabled="busy === 'apply'"
          @click="minimize(true)"
          ><PanelRightClose
        /></IconButton>
        <IconButton
          v-if="!drawer"
          label="关闭 AI 助手"
          :disabled="busy === 'apply'"
          @click="requestClose"
          ><X
        /></IconButton>
      </header>
      <Separator />
      <ScrollArea
        v-if="status && stage === 'result' && result && history.length > 1"
        orientation="horizontal"
        class="shrink-0"
        :viewport-tabindex="-1"
      >
        <div class="flex w-max gap-1 px-4 pt-3 pb-1" aria-label="最近的建议">
          <Button
            v-for="(item, i) in history"
            :key="item.result.ticket"
            type="button"
            size="sm"
            :disabled="!!busy"
            :variant="item === result ? 'secondary' : 'ghost'"
            :aria-pressed="item === result"
            @click="show(item)"
            >{{ i ? "上 " + i + " 版" : "最新建议" }}</Button
          >
        </div>
      </ScrollArea>
      <DraftCompare
        v-if="
          status && stage === 'compare' && result && plan && comparisonSource
        "
        :before="comparisonSource"
        :after="plan.draft"
        :redaction-count="result.result.redactionCount"
      >
        <p class="text-sm text-muted-foreground">
          采纳会基于 v{{ result.original.version }}
          新增一个共享草稿版本，不会发布或提交审核。
        </p>
      </DraftCompare>
      <ScrollArea
        v-else
        ref="viewport"
        viewport-label="AI 助手内容"
        class="min-h-0 min-w-0 flex-1 overflow-hidden [&>[data-slot=scroll-area-viewport]]:overscroll-contain"
      >
        <div
          v-motion:layout.change="stage"
          class="grid w-full min-w-0 grid-cols-1 gap-4 p-4"
        >
          <PageSkeleton
            v-if="!status && busy"
            label="正在读取助手配置"
            class="p-0"
          />
          <LoadError v-else-if="!status" :error="loadError" @retry="load" />
          <template v-else>
            <template v-if="stage === 'input'">
              <div
                v-if="status.service.enabled"
                class="flex min-w-0 items-center gap-1 text-xs text-muted-foreground"
              >
                <span class="truncate" :title="status.service.host"
                  >{{ status.service.host }} · {{ status.service.model }}</span
                >
                <Button as-child variant="link" size="sm" class="ml-auto"
                  ><a href="#space/ai-usage">用量</a></Button
                >
              </div>
              <div :inert="!!busy">
                <PromptFields
                  v-model="form"
                  :book-id="bookId"
                  :node-id="nodeId"
                  :target="target"
                  :status="status"
                  :drawer="drawer"
                  :issue="fieldError"
                  @choose="chooseAction"
                  @capture="selectTarget"
                  @reload="load"
                />
              </div>
            </template>
            <SendPreview
              v-else-if="stage === 'preview' && pending"
              :input="pending.input"
              :original="pending.original"
              :preview="pending.preview"
              :references="pending.fields.references"
            />
            <template v-else-if="stage === 'writing'">
              <div role="status" class="flex items-center gap-2 text-sm">
                <Spinner />{{ actionNames[form.action] }}中…<span v-if="bytes"
                  >{{ bytes.toLocaleString() }} 字节</span
                >
              </div>
              <p v-if="text" class="whitespace-pre-wrap text-sm wrap-anywhere">
                {{ text }}
              </p>
              <FieldDescription v-else
                >结果通过完整性校验后才能采纳。</FieldDescription
              >
            </template>
            <template v-else-if="stage === 'result' && result && choice">
              <div :inert="!!busy">
                <SuggestionView
                  :key="result.result.ticket"
                  v-model="choice"
                  :item="result"
                  :issue="fieldError"
                  @revise="revise"
                />
              </div>
            </template>
          </template>
        </div>
      </ScrollArea>
      <template v-if="status">
        <Separator />
        <footer
          class="grid min-w-0 shrink-0 grid-cols-1 gap-2 p-4 [@media(max-height:540px)]:p-2"
        >
          <FieldDescription v-if="unconfirmed" role="status"
            >采纳结果尚未确认，请重新加载文档并核对最新草稿。</FieldDescription
          >
          <FieldDescription
            v-else-if="outdated && stage !== 'writing'"
            role="status"
            >原稿已变化，当前建议不能直接采纳。请核对原文后重新预览。</FieldDescription
          >
          <div
            class="flex flex-wrap items-center gap-2 [&>button:first-child]:min-w-36"
          >
            <Button
              v-if="stage === 'writing'"
              variant="outline"
              type="button"
              @click="stop"
              ><Square />停止生成</Button
            >
            <Button
              v-else-if="remoteChanged || versionConflict || unconfirmed"
              variant="outline"
              :disabled="disabled"
              @click="refreshDraft"
              >重新加载文档</Button
            >
            <Button
              v-else-if="stale"
              variant="outline"
              :disabled="!!busy"
              @click="load"
              >重新加载助手状态</Button
            >
            <Button
              v-else-if="outdated"
              variant="outline"
              :disabled="disabled"
              @click="selectTarget"
              >重新获取原文</Button
            >
            <template v-else-if="stage === 'input'">
              <Button
                type="button"
                :disabled="disabled || !form.scope"
                @click="preview"
              >
                <Spinner v-if="busy" /><Sparkles v-else />{{
                  form.action === "normalize" ? "预览整理范围" : "预览发送内容"
                }}
              </Button>
            </template>
            <template v-else-if="stage === 'preview'">
              <Button type="button" :disabled="disabled" @click="generate"
                ><Send />{{
                  pending?.preview.local ? "确认整理" : "确认发送并生成"
                }}</Button
              >
              <Button
                type="button"
                variant="ghost"
                :disabled="disabled"
                @click="back"
                >修改要求</Button
              >
            </template>
            <template v-else-if="stage === 'result'">
              <Button type="button" :disabled="disabled" @click="compare"
                ><Spinner v-if="busy" /><Columns2 v-else />核对差异</Button
              >
              <Button
                type="button"
                variant="outline"
                :disabled="disabled"
                @click="back"
                ><RotateCw />重新生成</Button
              >
            </template>
            <template v-else-if="stage === 'compare'">
              <Button type="button" :disabled="disabled" @click="apply"
                ><Spinner v-if="busy" /><Check v-else /><ActionLabel
                  :busy="!!busy"
                  busy-label="保存中…"
                  label="采纳并保存草稿"
              /></Button>
              <Button
                type="button"
                variant="outline"
                :disabled="disabled"
                @click="back"
                ><ArrowLeft />返回建议</Button
              >
            </template>
            <Button
              v-if="(stage === 'input' || stage === 'preview') && result"
              type="button"
              variant="ghost"
              size="sm"
              :disabled="disabled"
              @click="show(result)"
              >查看上一版</Button
            >
          </div>
        </footer>
      </template>
    </div>
  </DefinePanel>
  <Sheet
    :open="drawer && !hidden"
    @update:open="!$event && drawer && !hidden && requestClose()"
  >
    <SheetContent
      side="right"
      class="w-full min-w-0 gap-0 sm:max-w-4xl"
      @close-auto-focus.prevent
    >
      <SheetHeader class="sr-only"
        ><SheetTitle>AI 写作助手</SheetTitle
        ><SheetDescription
          >{{ title }} · {{ heading }}</SheetDescription
        ></SheetHeader
      >
      <Panel />
    </SheetContent>
  </Sheet>
  <aside
    v-if="!drawer && !hidden"
    v-motion:layout
    aria-label="AI 写作助手"
    class="flex min-h-0 w-96 max-w-[45%] shrink-0"
  >
    <Separator orientation="vertical" /><Panel />
  </aside>
  <AlertDialog v-model:open="confirmClose">
    <DialogLayout confirmation>
      <AlertDialogHeader
        ><AlertDialogTitle
          >放弃未采纳的建议？</AlertDialogTitle
        ></AlertDialogHeader
      >
      <DialogBody
        ><AlertDialogDescription
          >关闭助手会清除本页的建议和输入，已保存的草稿不会改变。</AlertDialogDescription
        ></DialogBody
      >
      <AlertDialogFooter>
        <AlertDialogCancel>继续查看</AlertDialogCancel>
        <AlertDialogAction @click="emit('close')">放弃建议</AlertDialogAction>
      </AlertDialogFooter>
    </DialogLayout>
  </AlertDialog>
</template>
