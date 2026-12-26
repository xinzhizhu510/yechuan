<script setup lang="ts">
import { computed, nextTick, ref, shallowRef, useId, watch } from "vue";
import { TextQuote } from "@lucide/vue";
import { ApiError, message, type Book } from "@/api";
import { nodeApi } from "@/library/api";
import type { Document } from "@/library/model";
import DialogLayout from "@/components/DialogLayout.vue";
import DialogBody from "@/components/DialogBody.vue";
import LoadError from "@/components/LoadError.vue";
import {
  Dialog,
  DialogTitle,
  DialogTrigger,
  DialogHeader,
  DialogDescription,
  DialogFooter,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Field, FieldError, FieldLabel } from "@/components/ui/field";
import { Textarea } from "@/components/ui/textarea";
import { Skeleton } from "@/components/ui/skeleton";
import { fieldOffset, matchesAnchor, sourceOffset } from "./anchor";
import type { Anchor, Scope } from "./api";

const props = defineProps<{
  book: Book;
  doc: Document;
  version: number;
  scope: Scope;
  anchor?: Anchor | null;
  selectable?: boolean;
  disabled?: boolean;
}>();
const emit = defineEmits<{
  select: [value: Anchor | null];
  invalidate: [denied?: boolean];
  reviewed: [];
}>();
const id = useId();
const open = ref(false);
const attempt = ref(0);
const snapshot = shallowRef<Document>();
const field = ref<InstanceType<typeof Textarea>>();
const marker = ref<HTMLElement>();
const selection = shallowRef<Anchor | null>(null);
const error = ref("");
const invalid = computed(
  () =>
    !!selection.value &&
    !!snapshot.value &&
    !matchesAnchor(snapshot.value.body, selection.value),
);
const exact = computed(() =>
  snapshot.value &&
  props.anchor &&
  matchesAnchor(snapshot.value.body, props.anchor)
    ? props.anchor
    : null,
);

// 版本或权限变化时不得把旧选区带到新正文上。评论输入由上层保留，供用户重新核对。
watch(
  [
    () => props.book.id,
    () => props.book.role,
    () => props.doc.id,
    () => props.scope,
    () => props.version,
    () => props.disabled,
  ],
  () => {
    open.value = false;
    snapshot.value = undefined;
    selection.value = null;
  },
);
watch([open, attempt], async ([show], _, cleanup) => {
  if (!show || props.disabled) return;
  const request = new AbortController();
  cleanup(() => request.abort());
  const { signal } = request;
  error.value = "";
  snapshot.value = undefined;
  selection.value = null;
  try {
    const reader = props.book.role === "reader";
    // 阅读者没有历史版本接口权限。发起内部讨论时也必须读取最新已保存版本。
    const latest = reader || (props.selectable && props.scope === "internal");
    const result = await nodeApi(props.book.id, signal).read(
      props.doc.id,
      latest ? undefined : props.version,
    );
    if (signal.aborted) return;
    if (
      result.version !== props.version ||
      (props.scope === "published" &&
        (props.selectable || reader) &&
        result.published !== props.version)
    ) {
      error.value = "文档版本已变化，请重新核对讨论范围和原文。";
      emit("invalidate");
      return;
    }
    snapshot.value = result;
    await nextTick();
    if (signal.aborted) return;
    if (props.selectable) {
      const area = field.value?.element;
      area?.focus();
      if (area && exact.value) {
        const { start, end } = exact.value;
        area.setSelectionRange(
          fieldOffset(result.body, start),
          fieldOffset(result.body, end),
        );
        capture();
      }
    } else marker.value?.scrollIntoView({ block: "center" });
  } catch (reason) {
    if (signal.aborted) return;
    error.value = message(reason);
    if (
      reason instanceof ApiError &&
      [401, 403, 404, 409].includes(reason.status)
    )
      emit("invalidate", reason.status !== 409);
  }
});
function capture() {
  const area = field.value?.element;
  if (!area || !snapshot.value) return;
  const { body } = snapshot.value;
  const start = sourceOffset(body, area.selectionStart);
  const end = sourceOffset(body, area.selectionEnd);
  selection.value =
    start === end ? null : { start, end, quote: body.slice(start, end) };
}
function accept() {
  if (!snapshot.value || !props.selectable || props.disabled) return;
  capture();
  if (invalid.value) return;
  emit("select", selection.value);
  emit("reviewed");
  open.value = false;
}
function reset() {
  if (open.value) return;
  snapshot.value = undefined;
  selection.value = null;
  error.value = "";
}
</script>
<template>
  <Dialog v-model:open="open">
    <DialogTrigger as-child>
      <Button
        type="button"
        variant="outline"
        size="sm"
        :disabled="disabled || !version"
      >
        <TextQuote />{{
          selectable ? "核对原文" : anchor ? "查看引文" : "查看原文"
        }}
      </Button>
    </DialogTrigger>
    <DialogLayout class="h-[78dvh] sm:max-w-3xl" @close-auto-focus="reset">
      <DialogHeader class="min-w-0 pr-6">
        <DialogTitle class="truncate"
          >{{ snapshot?.title || "讨论原文" }} · v{{ version }}</DialogTitle
        >
        <DialogDescription>
          {{
            scope === "internal"
              ? "内部讨论，仅编辑成员可见。"
              : "发布版讨论，有阅读权的成员可见。"
          }}
          {{
            selectable
              ? "选中 Markdown 原文可引用至多 500 个字符，未选中时讨论整篇文档。"
              : ""
          }}
        </DialogDescription>
      </DialogHeader>
      <DialogBody class="flex-1" v-if="error"
        ><LoadError :error="error" @retry="attempt++"
      /></DialogBody>
      <Skeleton v-else-if="!snapshot" class="min-h-0 flex-1" />
      <Field
        v-else-if="selectable"
        class="min-h-0 flex-1"
        :data-invalid="invalid"
      >
        <FieldLabel :for="id" class="sr-only"
          >已保存的 Markdown 原文</FieldLabel
        >
        <Textarea
          ref="field"
          :id="id"
          readonly
          :model-value="snapshot.body"
          :aria-invalid="invalid"
          :aria-describedby="invalid ? id + '-error' : undefined"
          root-class="min-h-0 flex-1"
          class="min-h-0 flex-1 field-sizing-fixed overscroll-contain font-mono"
          @select="capture"
          @keyup="capture"
          @pointerup="capture"
        />
        <FieldError v-if="invalid" :id="id + '-error'"
          >请选择最多 500 个完整字符。</FieldError
        >
      </Field>
      <DialogBody v-else class="flex-1">
        <p v-if="anchor && !exact" role="status">
          引文与原文不一致，已取消高亮。
        </p>
        <pre
          class="whitespace-pre-wrap wrap-anywhere text-sm"
        ><template v-if="exact">{{ snapshot.body.slice(0, exact.start) }}<mark ref="marker" class="bg-primary/15 text-inherit">{{ exact.quote }}</mark>{{ snapshot.body.slice(exact.end) }}</template><template v-else>{{ snapshot.body }}</template></pre>
      </DialogBody>
      <DialogFooter>
        <Button type="button" variant="outline" @click="open = false"
          >关闭</Button
        >
        <Button
          v-if="selectable"
          type="button"
          class="sm:min-w-30"
          :disabled="!snapshot || disabled || invalid"
          @click="accept"
        >
          {{ selection ? "引用选区" : "确认整篇文档" }}
        </Button>
      </DialogFooter>
    </DialogLayout>
  </Dialog>
</template>
