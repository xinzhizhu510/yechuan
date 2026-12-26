<script setup lang="ts">
import { watch, ref, shallowRef, computed, nextTick, useId } from "vue";
import { Button } from "@/components/ui/button";
import DialogLayout from "@/components/DialogLayout.vue";
import DialogBody from "@/components/DialogBody.vue";
import {
  Dialog,
  DialogTitle,
  DialogDescription,
  DialogFooter,
  DialogHeader,
} from "@/components/ui/dialog";
import { Field, FieldLabel } from "@/components/ui/field";
import OptionSelect from "@/components/OptionSelect.vue";
import { SelectItem } from "@/components/ui/select";
import FormError from "@/components/FormError.vue";
import LoadError from "@/components/LoadError.vue";
import { nodeApi } from "./api";
import { ApiError, message } from "@/api";
import { vMotion } from "@/lib/motion";
import MarkdownBody from "@/components/MarkdownBody.vue";
import DocumentSurface from "@/components/DocumentSurface.vue";
import { render } from "@/workspace";
import type { Document, Entry, Revision } from "./model";
const props = defineProps<{
  open: boolean;
  doc: Entry;
  publishedHit?: { version: number; line: number };
  bookId: string;
  review: boolean;
  edit: boolean;
  manage: boolean;
  busy: boolean;
  unavailable: boolean;
  writeReview: string;
}>();
const emit = defineEmits<{
  close: [];
  checkWrite: [];
  denied: [error: ApiError, id: string];
  refresh: [];
  apply: [cmd: "revert" | "approve" | "reject", version: number];
}>();
const versions = shallowRef<Revision[]>([]),
  snapshot = shallowRef<Document>();
const error = ref("");
const version = ref(props.review ? props.doc.pending : props.doc.version);
const scope = useId();
const content = computed(() =>
  render(snapshot.value?.body ?? "", undefined, scope),
);
const preview = ref<InstanceType<typeof DocumentSurface>>();
const reload = ref(0);
let controller: AbortController;
function failed(e: unknown) {
  if (
    e instanceof ApiError &&
    (e.status === 401 ||
      e.status === 403 ||
      e.code === "book_not_found" ||
      e.code === "node_not_found")
  ) {
    emit("denied", e, props.doc.id);
    return;
  }
  error.value = message(e);
}
function retry() {
  if (versions.value.length || props.review || props.publishedHit)
    void load(version.value);
  else reload.value++;
}
async function load(target: number) {
  // 快速切回同一版本时，仅按版本号无法识别上一次读取的迟到响应。
  controller.abort();
  controller = new AbortController();
  const { signal } = controller;
  version.value = target;
  snapshot.value = undefined;
  error.value = "";
  try {
    const result = await nodeApi(props.bookId, signal).read(
      props.doc.id,
      target,
    );
    if (signal.aborted || target !== version.value) return;
    if (props.publishedHit && result.published !== target) {
      error.value = "发布版本已变化，请关闭后重新搜索。";
      return;
    }
    snapshot.value = result;
    if (props.publishedHit) {
      const { line } = props.publishedHit;
      await nextTick();
      if (!signal.aborted) preview.value?.locate(line);
    }
  } catch (e) {
    if (!signal.aborted && target === version.value) failed(e);
  }
}
watch(
  [() => props.open, () => props.bookId, () => props.doc.id, reload],
  async ([open], _, cleanup) => {
    if (!open) return;
    controller = new AbortController();
    const { signal } = controller;
    cleanup(() => controller.abort());
    versions.value = [];
    error.value = "";
    snapshot.value = undefined;
    version.value =
      props.publishedHit?.version ??
      (props.review ? props.doc.pending : props.doc.version);
    try {
      if (!props.review && !props.publishedHit) {
        const items = await nodeApi(props.bookId, signal).history(props.doc.id);
        if (signal.aborted) return;
        versions.value = items;
      }
      await load(version.value);
    } catch (e) {
      if (!signal.aborted) failed(e);
    }
  },
  { immediate: true },
);
</script>
<template>
  <Dialog :open="open" @update:open="!$event && !busy && emit('close')">
    <DialogLayout
      :show-close-button="!busy"
      :size="doc.kind === 'folder' ? 'compact' : 'settings'"
    >
      <DialogHeader>
        <DialogTitle>{{
          publishedHit
            ? "已发布版本 · v" + publishedHit.version
            : review
              ? "审核文档"
              : doc.kind === "folder"
                ? "目录名称历史"
                : "历史版本"
        }}</DialogTitle>
        <DialogDescription>{{
          publishedHit
            ? "搜索命中已发布版本。关闭后可查看最新共享草稿。"
            : review
              ? "通过后只发布以下送审快照，保留之后的草稿。"
              : doc.kind === "folder"
                ? edit
                  ? "恢复后，目录名称将立即对成员生效，子项和位置保持不变。"
                  : "可查看目录名称的历次变更。"
                : edit
                  ? "恢复旧版本将生成新的共享草稿，已发布内容保持不变。"
                  : "文集已归档，历史版本只读。"
        }}</DialogDescription>
      </DialogHeader>
      <DocumentSurface
        v-if="snapshot && publishedHit"
        ref="preview"
        :title="snapshot.title"
        :body="snapshot.body"
        :content="content"
        :zoom="100"
      />
      <template v-else>
        <Field v-if="!review && !publishedHit" class="min-w-0 shrink-0">
          <FieldLabel for="revision">选择版本</FieldLabel>
          <OptionSelect
            class="w-full"
            id="revision"
            :model-value="version"
            :disabled="busy || !!writeReview || !versions.length"
            @update:model-value="load(Number($event))"
          >
            <SelectItem
              v-for="v in versions"
              :key="v.version"
              :value="v.version"
              >v{{ v.version }}
              {{
                v.version === doc.published
                  ? doc.kind === "folder"
                    ? "· 当前名称"
                    : "· 已发布"
                  : ""
              }}{{ v.version === doc.pending ? "· 待审核" : "" }} ·
              {{ v.author }} ·
              {{ new Date(v.createdAt).toLocaleString() }}</SelectItem
            >
          </OptionSelect>
        </Field>
        <DialogBody :key="version" class="flex-1">
          <div class="grid min-w-0 grid-cols-1 gap-4 p-1">
            <LoadError v-if="error" :error="error" @retry="retry" />
            <article
              v-if="snapshot"
              v-motion:document="version"
              class="prose prose-neutral dark:prose-invert mx-auto w-full min-w-0 max-w-3xl wrap-anywhere"
            >
              <h2
                v-if="content.firstTitle !== snapshot.title.trim()"
                class="mb-[0.6em]"
              >
                {{ snapshot.title }} · v{{ version }}
              </h2>
              <span v-else class="mb-3 block text-sm text-muted-foreground"
                >版本 v{{ version }}</span
              >
              <MarkdownBody v-if="doc.kind === 'doc'" :content="content" />
            </article>
          </div>
        </DialogBody>
      </template>
      <FormError kind="review" v-if="writeReview" :message="writeReview" />
      <Button
        v-else-if="unavailable"
        variant="outline"
        size="sm"
        @click="emit('refresh')"
        >重新加载文集列表</Button
      >
      <DialogFooter>
        <Button variant="outline" :disabled="busy" @click="emit('close')"
          >关闭</Button
        >
        <Button v-if="writeReview" :disabled="busy" @click="emit('checkWrite')"
          >关闭并重新加载</Button
        >
        <template v-else-if="review && manage">
          <Button
            variant="secondary"
            :disabled="busy || unavailable || !snapshot"
            @click="emit('apply', 'reject', version)"
            >驳回</Button
          >
          <Button
            :disabled="busy || unavailable || !snapshot"
            @click="emit('apply', 'approve', version)"
            >通过并发布</Button
          >
        </template>
        <Button
          v-else-if="!review && edit && !publishedHit"
          :disabled="busy || unavailable || !snapshot || version >= doc.version"
          @click="emit('apply', 'revert', version)"
          >{{ doc.kind === "folder" ? "恢复此名称" : "恢复为草稿" }}</Button
        >
      </DialogFooter>
    </DialogLayout>
  </Dialog>
</template>
