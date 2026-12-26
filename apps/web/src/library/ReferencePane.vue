<script setup lang="ts">
import { computed, ref, shallowRef, watch, useId } from "vue";
import { X } from "@lucide/vue";
import { ApiError, message } from "@/api";
import { vMotion } from "@/lib/motion";
import DocumentSurface from "@/components/DocumentSurface.vue";
import TreeSelect from "@/components/TreeSelect.vue";
import IconButton from "@/components/IconButton.vue";
import LoadError from "@/components/LoadError.vue";
import { Empty, EmptyDescription } from "@/components/ui/empty";
import { Separator } from "@/components/ui/separator";
import { Skeleton } from "@/components/ui/skeleton";
import { render } from "@/workspace";
import { nodeApi } from "./api";
import { entryOptions, type Document, type Entry } from "./model";

const props = defineProps<{
  bookId: string;
  currentId: string;
  entries: Entry[];
  zoom: number;
  stale: boolean;
}>();
const selected = defineModel<string>({ required: true });
const emit = defineEmits<{ close: []; invalidate: [] }>();
const choices = computed(() =>
  props.entries.filter(
    (item) =>
      item.kind === "doc" && !item.deleted && item.id !== props.currentId,
  ),
);
const options = computed(() => entryOptions(props.entries, choices.value));
const target = computed(() =>
  choices.value.find((item) => item.id === selected.value),
);
const doc = shallowRef<Document>();
const scope = useId();
const content = computed(() => render(doc.value?.body ?? "", undefined, scope));
const attempt = ref(0);
const error = ref("");

// 只读取选中的一篇。目录轮询返回相同版本时保留滚动位置，目标或授权变化时卸载旧正文。
watch(
  [
    () => props.bookId,
    () => target.value?.id,
    () => target.value?.version,
    attempt,
  ],
  async ([bookId, id], _, cleanup) => {
    doc.value = undefined;
    error.value = "";
    if (!id) {
      if (selected.value) selected.value = "";
      return;
    }
    const request = new AbortController();
    cleanup(() => request.abort());
    try {
      const result = await nodeApi(bookId, request.signal).read(id);
      if (!request.signal.aborted) doc.value = result;
    } catch (e) {
      if (request.signal.aborted) return;
      error.value = message(e);
      if (e instanceof ApiError && [403, 404].includes(e.status))
        emit("invalidate");
    }
  },
  { immediate: true },
);
</script>
<template>
  <section
    class="flex min-h-0 min-w-0 flex-1 flex-col"
    aria-label="只读对照文档"
  >
    <header class="flex shrink-0 items-center gap-2 px-3 py-2">
      <span class="shrink-0 text-sm text-muted-foreground">只读对照</span>
      <div class="min-w-0 flex-1">
        <TreeSelect
          v-model="selected"
          :options="options"
          :disabled="stale || !options.length"
          placeholder="选择对照文档"
        />
      </div>
      <IconButton label="关闭对照" @click="emit('close')"><X /></IconButton>
    </header>
    <Separator />
    <Empty v-if="!target"
      ><EmptyDescription>{{
        options.length
          ? "选择同一文集中的另一篇文档进行对照。"
          : "当前文集没有其他可读文档。"
      }}</EmptyDescription></Empty
    >
    <LoadError
      v-else-if="error"
      :error="error"
      :loading="stale"
      @retry="attempt++"
    />
    <div
      v-else-if="doc"
      v-motion:document="doc.id"
      class="flex min-h-0 min-w-0 flex-1"
    >
      <DocumentSurface
        :key="doc.id"
        :title="doc.title"
        :body="doc.body"
        :content="content"
        :chapters="{ currentId: doc.id, items: entries, bookId }"
        :zoom="zoom"
      />
    </div>
    <Skeleton v-else class="m-6 h-16" />
  </section>
</template>
