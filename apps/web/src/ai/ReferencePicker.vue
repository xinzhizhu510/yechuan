<script setup lang="ts">
import { computed, nextTick, ref, shallowRef, useId, watch } from "vue";
import {
  ArrowLeft,
  ChevronLeft,
  ChevronRight,
  FilePlus,
  RefreshCw,
  Search,
  X,
} from "@lucide/vue";
import { ApiError, message, type Book } from "@/api";
import { useSpaces } from "@/spaces/context";
import { bookApi } from "@/team/api";
import type { Document } from "@/library/model";
import { fieldOffset, sourceOffset } from "@/comments/anchor";
import {
  changeFilter,
  parseSearch,
  searchPath,
  sourceLabel,
  type Hit,
} from "@/search/model";
import { useResults } from "@/search/useResults";
import ResultLabel from "@/search/ResultLabel.vue";
import DialogLayout from "@/components/DialogLayout.vue";
import DialogBody from "@/components/DialogBody.vue";
import IconButton from "@/components/IconButton.vue";
import LoadError from "@/components/LoadError.vue";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@/components/ui/dialog";
import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
  FieldTitle,
} from "@/components/ui/field";
import { Checkbox } from "@/components/ui/checkbox";
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from "@/components/ui/input-group";
import { Empty, EmptyDescription } from "@/components/ui/empty";
import { Skeleton } from "@/components/ui/skeleton";
import { Textarea } from "@/components/ui/textarea";
import { vMotion } from "@/lib/motion";
import { allowedReference, readReference } from "./reference";
import type { ReferenceSource } from "./types";

const props = defineProps<{ bookId: string; nodeId: string }>();
const references = defineModel<ReferenceSource[]>({ required: true });
const { current, user } = useSpaces();
const id = useId();
const limit = 5;
const pageSize = 10;
const opened = ref(false);
const keyword = ref("");
const page = ref(1);
const books = shallowRef<Book[]>();
const catalogError = ref("");
const reload = ref(0);
const target = shallowRef<ReferenceSource>();
const alternate = shallowRef<ReferenceSource>();
const snapshot = shallowRef<Document>();
const readError = ref("");
const retryRead = ref(0);
const whole = ref(false);
const range = shallowRef<ReferenceSource["range"]>();
const field = ref<InstanceType<typeof Textarea>>();
const search = ref<InstanceType<typeof InputGroupInput>>();
let trigger: HTMLElement | null = null;

const query = computed(() => changeFilter(keyword.value, "kind", "doc"));
const path = computed(() =>
  opened.value && !target.value && books.value
    ? searchPath({ text: query.value, bookId: "" }, page.value, pageSize)
    : "",
);
const { rows, total, loading, error, invalidQuery, refreshError, retry } =
  useResults(
    () => path.value,
    () => books.value ?? [],
    220,
  );
const pages = computed(() => Math.max(1, Math.ceil(total.value / pageSize)));
const terms = computed(() => parseSearch(query.value).terms);
const catalog = computed(
  () => new Map(books.value?.map((book) => [book.id, book] as const)),
);
const results = computed(() =>
  rows.value.filter(
    (hit) =>
      hit.kind === "doc" &&
      hit.nodeId !== props.nodeId &&
      !references.value.some((item) => item.nodeId === hit.nodeId) &&
      hit.matches.some(
        (m) =>
          m.source !== "book" &&
          allowedReference(catalog.value.get(hit.bookId), m.source),
      ),
  ),
);
const editing = computed(() =>
  references.value.find((item) => item.nodeId === target.value?.nodeId),
);
const text = computed(() => {
  const body = snapshot.value?.body ?? "";
  if (whole.value) return body;
  return range.value ? body.slice(range.value.start, range.value.end) : "";
});
const bytes = computed(() => new TextEncoder().encode(text.value).byteLength);
const invalid = computed(() => {
  if (!snapshot.value || (!whole.value && !range.value)) return "";
  if (!text.value.trim()) return "请选取含有正文的范围。";
  if (/[\uD800-\uDFFF]/u.test(text.value)) return "请选择完整字符。";
  if (bytes.value > 24000) return "材料总量上限为 24,000 字节，请缩小选区。";
  return "";
});

function show(event: Event, source?: ReferenceSource) {
  trigger = event.currentTarget as HTMLElement;
  target.value = source;
  opened.value = true;
}
function remove(nodeId: string) {
  references.value = references.value.filter((item) => item.nodeId !== nodeId);
}
watch(
  [
    () => user.value.id,
    () => current.value.id,
    () => props.bookId,
    () => props.nodeId,
  ],
  () => {
    opened.value = false;
    references.value = [];
  },
);
watch(keyword, () => {
  page.value = 1;
});
watch([opened, reload], async ([showing], _, cleanup) => {
  books.value = undefined;
  catalogError.value = "";
  if (!showing) {
    target.value = undefined;
    keyword.value = "";
    return;
  }
  const request = new AbortController();
  cleanup(() => request.abort());
  try {
    // 普通搜索允许查阅归档文集。引用只保留当前空间中可用的文集和版本。
    const items = await bookApi.list(request.signal);
    if (!request.signal.aborted) books.value = items;
  } catch (reason) {
    if (!request.signal.aborted) catalogError.value = message(reason);
  }
});
watch([target, books, retryRead], async ([source, list], _, cleanup) => {
  snapshot.value = undefined;
  alternate.value = undefined;
  readError.value = "";
  range.value = undefined;
  whole.value = false;
  if (!opened.value || !source || !list) return;
  const request = new AbortController();
  const { signal } = request;
  cleanup(() => request.abort());
  try {
    if (!allowedReference(catalog.value.get(source.bookId), source.source)) {
      throw new ApiError(
        403,
        "ai_reference_denied",
        "来源文集已归档或你已无权引用该版本，请重新选择。",
      );
    }
    const { item: doc, alternate: other } = await readReference(source, signal);
    if (signal.aborted) return;
    snapshot.value = doc;
    alternate.value = other;
    whole.value = editing.value?.version === source.version && !source.range;
    await nextTick();
    if (signal.aborted) return;
    const area = field.value?.element;
    area?.focus();
    if (area && source.range) {
      range.value = source.range;
      area.setSelectionRange(
        fieldOffset(doc.body, source.range.start),
        fieldOffset(doc.body, source.range.end),
      );
    }
  } catch (reason) {
    if (signal.aborted) return;
    readError.value = message(reason);
    if (
      editing.value?.version === source.version &&
      reason instanceof ApiError &&
      [401, 403, 404, 409].includes(reason.status)
    )
      remove(source.nodeId);
  }
});
function choose(hit: Hit) {
  const match = hit.matches.find(
    (m) =>
      m.source !== "book" &&
      allowedReference(catalog.value.get(hit.bookId), m.source),
  );
  if (!match || match.source === "book" || refreshError.value || loading.value)
    return;
  target.value = {
    bookId: hit.bookId,
    nodeId: hit.nodeId,
    title: match.title,
    source: match.source,
    version: match.version,
  };
}
function chooseFirst(event: KeyboardEvent) {
  if (event.isComposing || event.keyCode === 229) return;
  event.preventDefault();
  if (results.value[0]) choose(results.value[0]);
}
function back() {
  target.value = undefined;
  nextTick(() => search.value?.$el.focus());
}
function switchVersion() {
  const next = alternate.value;
  if (next)
    target.value =
      next.version === editing.value?.version ? editing.value : next;
}
function restoreFocus(event: Event) {
  if (trigger?.isConnected && !trigger.matches(":disabled")) {
    event.preventDefault();
    trigger.focus();
  }
  trigger = null;
}
function capture() {
  const area = field.value?.element;
  if (!area || !snapshot.value) return;
  const { body } = snapshot.value;
  const start = sourceOffset(body, area.selectionStart);
  const end = sourceOffset(body, area.selectionEnd);
  range.value = start < end ? { start, end } : undefined;
  // 如果在确认全文后重新框选，按新选区处理，避免将范围扩大为整篇。
  if (range.value) whole.value = false;
}
function confirm() {
  const source = target.value;
  if (!source || !snapshot.value || source.nodeId === props.nodeId) return;
  if (!whole.value) capture();
  if (
    invalid.value ||
    !text.value ||
    (!editing.value && references.value.length >= limit)
  )
    return;
  const item: ReferenceSource = {
    ...source,
    title: snapshot.value.title,
    range: whole.value ? undefined : range.value,
  };
  references.value = editing.value
    ? references.value.map((r) => (r.nodeId === source.nodeId ? item : r))
    : [...references.value, item];
  opened.value = false;
}
</script>

<template>
  <div class="grid min-w-0 grid-cols-1 gap-2">
    <div class="flex flex-wrap items-center justify-between gap-1">
      <FieldTitle>参考文档 · {{ references.length }}/{{ limit }}</FieldTitle>
      <Button
        type="button"
        size="sm"
        variant="outline"
        :disabled="references.length >= limit"
        @click="show($event)"
      >
        <FilePlus />添加引用
      </Button>
    </div>
    <div
      v-for="item in references"
      :key="item.nodeId"
      class="flex min-w-0 items-center gap-1"
    >
      <Button
        type="button"
        size="sm"
        variant="secondary"
        class="h-auto min-w-0 flex-1 justify-start py-1.5"
        :aria-label="'修改引用范围，' + item.title"
        @click="show($event, item)"
      >
        <span class="grid min-w-0 grid-cols-1 text-left">
          <span class="truncate" :title="item.title">{{ item.title }}</span>
          <span class="text-xs font-normal text-muted-foreground"
            >{{ sourceLabel[item.source] }} v{{ item.version }} ·
            {{ item.range ? "选段" : "全文" }}</span
          >
        </span>
      </Button>
      <IconButton
        :label="'移除引用，' + item.title"
        @click="remove(item.nodeId)"
        ><X
      /></IconButton>
    </div>
    <Dialog v-model:open="opened">
      <DialogLayout
        size="panel"
        @close-auto-focus="restoreFocus"
        @open-auto-focus.prevent="search?.$el.focus()"
      >
        <DialogHeader class="min-w-0 pr-6">
          <DialogTitle class="truncate" :title="snapshot?.title">
            {{ target ? snapshot?.title || "核对原文" : "添加参考文档" }}
          </DialogTitle>
          <DialogDescription v-if="target" class="truncate">
            {{ catalog.get(target.bookId)?.name }} ·
            {{ sourceLabel[target.source] }} v{{ target.version }}
          </DialogDescription>
          <DialogDescription v-else
            >在当前空间搜索，选中后核对版本和引用范围。</DialogDescription
          >
        </DialogHeader>
        <template v-if="!target">
          <Field class="shrink-0 gap-1" :data-invalid="invalidQuery">
            <InputGroup>
              <InputGroupInput
                ref="search"
                v-model="keyword"
                type="search"
                placeholder="搜索标题、路径或正文"
                maxlength="512"
                aria-label="搜索参考文档"
                :aria-invalid="invalidQuery"
                :aria-describedby="invalidQuery ? id + '-query' : undefined"
                @keydown.enter="chooseFirst"
              />
              <InputGroupAddon><Search /></InputGroupAddon>
            </InputGroup>
            <FieldError v-if="invalidQuery" :id="id + '-query'">{{
              error
            }}</FieldError>
          </Field>
        </template>
        <!-- 切换版本时立即撤下旧正文，切换入口保留在同一行，等权限和版本核对完成再启用。 -->
        <div
          v-else
          class="flex min-h-8 shrink-0 items-center justify-between gap-2"
        >
          <FieldLabel :for="snapshot ? id + '-body' : undefined">
            <span>选取<span class="max-sm:sr-only"> Markdown </span>原文</span>
          </FieldLabel>
          <Button
            v-if="alternate || (!snapshot && !catalogError && !readError)"
            type="button"
            size="sm"
            variant="outline"
            class="w-40 min-w-0"
            :disabled="!alternate || !snapshot"
            @click="switchVersion"
          >
            <span class="truncate">
              {{
                alternate
                  ? "切换至" +
                    sourceLabel[alternate.source] +
                    " v" +
                    alternate.version
                  : "正在读取版本…"
              }}
            </span>
          </Button>
        </div>
        <DialogBody v-if="catalogError || readError" class="flex-1">
          <LoadError
            :error="catalogError || readError"
            @retry="catalogError ? reload++ : retryRead++"
          />
        </DialogBody>
        <div
          v-else-if="
            !books || (target && !snapshot) || (loading && !rows.length)
          "
          role="status"
          class="min-h-0 flex-1"
        >
          <span class="sr-only">正在读取文档…</span>
          <Skeleton class="h-full" />
        </div>
        <Field
          v-else-if="target && snapshot"
          class="min-h-0 flex-1 gap-2"
          :data-invalid="!!invalid"
        >
          <Textarea
            ref="field"
            :id="id + '-body'"
            readonly
            :model-value="snapshot.body"
            :aria-invalid="!!invalid"
            :aria-describedby="id + '-scope'"
            root-class="min-h-0 flex-1"
            class="min-h-0 flex-1 field-sizing-fixed overscroll-contain font-mono"
            @select="capture"
            @pointerup="capture"
            @keyup="capture"
          />
          <div
            class="grid min-h-10 shrink-0 grid-cols-[auto_auto_minmax(0,1fr)] items-start gap-2 sm:min-h-5"
          >
            <Checkbox
              :id="id + '-whole'"
              :model-value="whole"
              @update:model-value="whole = $event === true"
            />
            <FieldLabel :for="id + '-whole'">引用全文</FieldLabel>
            <FieldDescription v-if="!invalid" :id="id + '-scope'" role="status">
              {{
                text
                  ? (whole ? "全文" : "已选") +
                    " " +
                    bytes.toLocaleString() +
                    " 字节"
                  : "请选中文字或勾选全文"
              }}
            </FieldDescription>
            <FieldError v-else :id="id + '-scope'">{{ invalid }}</FieldError>
          </div>
        </Field>
        <DialogBody v-else :key="path" class="flex-1">
          <LoadError
            v-if="error && !invalidQuery"
            :error="error"
            @retry="retry"
          />
          <div
            v-else-if="results.length"
            v-motion:layout
            class="grid min-w-0 grid-cols-1 gap-1 p-1"
          >
            <Button
              v-for="item in results"
              :key="item.nodeId"
              type="button"
              variant="ghost"
              class="h-auto min-w-0 justify-start py-2"
              :disabled="loading || refreshError"
              @click="choose(item)"
            >
              <ResultLabel :hit="item" :terms="terms" compact />
            </Button>
          </div>
          <Empty v-else-if="!invalidQuery" role="status">
            <EmptyDescription>
              {{
                !path
                  ? "输入关键词查找文档。最多引用 5 篇。"
                  : total
                    ? "本页没有可添加的文档，已排除当前文档、已引用文档和归档文集。"
                    : "没有匹配的文档，请更换关键词。"
              }}
            </EmptyDescription>
          </Empty>
        </DialogBody>
        <DialogFooter class="flex-row flex-nowrap items-center">
          <Button
            v-if="target && !editing"
            type="button"
            variant="ghost"
            size="sm"
            class="mr-auto"
            @click="back"
          >
            <ArrowLeft /><span
              >返回<span class="max-sm:sr-only">搜索</span></span
            >
          </Button>
          <div
            v-if="!target && path && !invalidQuery"
            class="mr-auto flex min-w-0 items-center gap-1"
          >
            <IconButton
              label="上一页"
              :disabled="loading || page <= 1"
              @click="page--"
              ><ChevronLeft
            /></IconButton>
            <span
              class="w-20 truncate text-center text-sm text-muted-foreground tabular-nums"
              >{{ page }} /
              {{ (loading && !rows.length) || error ? "…" : pages }}</span
            >
            <IconButton
              label="下一页"
              :disabled="loading || page >= pages"
              @click="page++"
              ><ChevronRight
            /></IconButton>
          </div>
          <IconButton
            v-if="!target && refreshError"
            label="重新加载"
            :disabled="loading"
            @click="retry"
          >
            <RefreshCw />
          </IconButton>
          <Button
            v-if="target"
            type="button"
            :disabled="!snapshot || !text || !!invalid"
            @click="confirm"
          >
            {{ whole ? "引用全文" : "引用选段" }}
          </Button>
          <Button type="button" variant="outline" @click="opened = false"
            >取消</Button
          >
        </DialogFooter>
      </DialogLayout>
    </Dialog>
  </div>
</template>
