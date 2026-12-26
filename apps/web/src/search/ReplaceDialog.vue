<script setup lang="ts">
import { useSpaces } from "@/spaces/context";
import DialogBody from "@/components/DialogBody.vue";
import DialogLayout from "@/components/DialogLayout.vue";
import { computed, nextTick, ref, watch } from "vue";
import { useMediaQuery } from "@vueuse/core";
import { BookOpen, Check, ChevronDown, FileText, Search } from "@lucide/vue";
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from "@/components/ui/input-group";
import {
  Dialog,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Checkbox } from "@/components/ui/checkbox";
import { Field, FieldError, FieldLabel } from "@/components/ui/field";
import OptionSelect from "@/components/OptionSelect.vue";
import { SelectItem } from "@/components/ui/select";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import FormError from "@/components/FormError.vue";
import LoadError from "@/components/LoadError.vue";
import ListPagination from "@/components/ListPagination.vue";
import { Separator } from "@/components/ui/separator";
import { Skeleton } from "@/components/ui/skeleton";
import { vMotion } from "@/lib/motion";
import {
  Empty,
  EmptyHeader,
  EmptyTitle,
  EmptyDescription,
} from "@/components/ui/empty";
import type { Book } from "@/api";
import type { Condition } from "./model";
import { replaceScopes, candidateKey } from "./replace";
import { useReplacement } from "./useReplacement";
import ChangeReview from "./ChangeReview.vue";
const { current: space } = useSpaces();

const props = defineProps<{
  query: Condition;
  books: Book[];
  stale?: boolean;
}>();
const emit = defineEmits<{ changed: []; refresh: [] }>();
const wide = useMediaQuery("(min-width: 768px)");
const opened = defineModel<boolean>("open", { required: true });
const {
  rule,
  books,
  selectedBooks,
  invalidBooks,
  selectBook,
  result,
  current,
  active,
  approvals,
  states,
  pending,
  totalPages,
  valid,
  findError,
  replaceError,
  loading,
  saving,
  locked,
  problem,
  previewError,
  previewPage,
  processed,
  start,
  reset,
  preview,
  apply,
  review,
} = useReplacement(props, () => emit("changed"));
const form = ref<HTMLFormElement>();
const bookFilter = ref("");
// 重新预览会立即撤下旧差异。翻页时仅保留禁用的分页控件，不能继续展示或操作上一页的文档。
const pager = computed<
  | { page: number; pageSize: number; total: number; pageCount: number }
  | undefined
>((previous) => {
  if (loading.value) return previous;
  if (!result.value?.items.length || result.value.total <= 5 || processed.value)
    return;
  const { page, pageSize, total } = result.value;
  return { page, pageSize, total, pageCount: totalPages.value };
});
const visibleBooks = computed(() => {
  const keyword = bookFilter.value.trim().toLowerCase();
  return books.value.filter((book) =>
    (book.group + " / " + book.name).toLowerCase().includes(keyword),
  );
});
const touched = ref(false);
const findMessage = computed(
  () =>
    findError.value ||
    (touched.value && !rule.find ? "请输入要查找的原文。" : ""),
);
const invalidRange = computed(
  () => invalidBooks.value || selectedBooks.value.length > 100,
);
async function submit() {
  if (locked.value || approvals.size) return;
  touched.value = true;
  if (valid.value) return preview();
  await nextTick();
  form.value?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
}
watch(
  opened,
  (show) => {
    if (show) {
      touched.value = false;
      start();
    } else reset();
  },
  { immediate: true },
);
</script>
<template>
  <Dialog :open="opened" @update:open="!saving && (opened = $event)">
    <DialogLayout
      size="workspace"
      :data-space-preview="!!result && !processed"
      :show-close-button="!saving"
    >
      <DialogHeader class="min-w-0 shrink-0 pr-6">
        <DialogTitle class="truncate" :title="space.name"
          >跨文集批量替换 · {{ space.name }}</DialogTitle
        >
        <DialogDescription
          >按原文精确匹配，区分大小写。预览有效期为 15
          分钟。逐篇核对后只保存为新草稿，已发布内容和待审版本保持不变。</DialogDescription
        >
      </DialogHeader>
      <Button
        v-if="stale"
        size="sm"
        variant="outline"
        :disabled="saving"
        @click="emit('refresh')"
        >重新加载</Button
      >
      <DialogBody
        :class="
          (result?.items.length && current) || pager ? 'max-h-[42%]' : 'flex-1'
        "
      >
        <div class="grid min-w-0 gap-3 p-1">
          <form
            ref="form"
            novalidate
            class="grid min-w-0 grid-cols-2 items-start gap-3 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_8rem_10.5rem_7rem]"
            @submit.prevent="submit"
          >
            <Field
              ><FieldLabel for="replace-find">查找原文</FieldLabel>
              <Input
                id="replace-find"
                v-model="rule.find"
                placeholder="输入单行原文"
                maxlength="512"
                required
                :aria-invalid="!!findMessage"
                :aria-describedby="
                  findMessage ? 'replace-find-error' : undefined
                "
                :disabled="locked || !!approvals.size"
              />
              <FieldError v-if="findMessage" id="replace-find-error">{{
                findMessage
              }}</FieldError>
            </Field>
            <Field
              ><FieldLabel for="replace-with">替换为</FieldLabel>
              <Input
                id="replace-with"
                v-model="rule.replace"
                placeholder="留空表示删除"
                maxlength="512"
                :aria-invalid="!!replaceError"
                :aria-describedby="
                  replaceError ? 'replace-with-error' : undefined
                "
                :disabled="locked || !!approvals.size"
              />
              <FieldError v-if="replaceError" id="replace-with-error">{{
                replaceError
              }}</FieldError>
            </Field>
            <OptionSelect
              class="md:mt-8"
              aria-label="替换范围"
              :model-value="rule.scope"
              @update:model-value="
                rule.scope = $event as keyof typeof replaceScopes
              "
              :disabled="locked || !!approvals.size"
            >
              <SelectItem
                v-for="(label, key) in replaceScopes"
                :key="key"
                :value="key"
                >{{ label }}</SelectItem
              >
            </OptionSelect>
            <Field class="min-w-0 md:mt-8" :data-invalid="invalidRange">
              <Popover @update:open="$event && (bookFilter = '')">
                <PopoverTrigger as-child>
                  <Button
                    type="button"
                    variant="outline"
                    class="min-w-0 justify-between"
                    aria-label="选择替换文集"
                    :aria-invalid="invalidRange"
                    :aria-describedby="
                      invalidRange ? 'replace-books-error' : undefined
                    "
                    :disabled="locked || !!approvals.size"
                    ><BookOpen class="max-md:hidden" /><span class="truncate">{{
                      selectedBooks.length
                        ? "已选 " + selectedBooks.length + " 本"
                        : "全部可编辑文集"
                    }}</span
                    ><ChevronDown
                  /></Button>
                </PopoverTrigger>
                <PopoverContent
                  align="end"
                  class="flex h-96 max-h-(--reka-popover-content-available-height) flex-col gap-3 [@media(max-height:540px)]:gap-2 [@media(max-height:540px)]:p-2"
                >
                  <div class="flex shrink-0 items-center justify-between gap-2">
                    <span class="text-sm font-medium">限定文集</span>
                    <Button
                      type="button"
                      size="sm"
                      variant="ghost"
                      :disabled="locked || !!approvals.size"
                      @click="selectedBooks = []"
                      >使用全部</Button
                    >
                  </div>
                  <InputGroup class="shrink-0">
                    <InputGroupInput
                      v-model="bookFilter"
                      type="search"
                      aria-label="筛选可编辑文集"
                      placeholder="搜索文集或分组"
                    />
                    <InputGroupAddon><Search /></InputGroupAddon>
                  </InputGroup>
                  <DialogBody class="flex-1"
                    ><div class="grid gap-3 p-1">
                      <p class="text-xs text-muted-foreground">
                        未指定时搜索全部可编辑文集，最多可指定 100 本。
                      </p>
                      <p
                        v-if="!visibleBooks.length"
                        role="status"
                        class="text-sm text-muted-foreground"
                      >
                        没有匹配的文集
                      </p>
                      <Field
                        v-for="book in visibleBooks"
                        :key="book.id"
                        orientation="horizontal"
                      >
                        <Checkbox
                          :id="'replace-' + book.id"
                          :model-value="selectedBooks.includes(book.id)"
                          :disabled="
                            locked ||
                            !!approvals.size ||
                            (selectedBooks.length === 1 &&
                              selectedBooks[0] === book.id) ||
                            (selectedBooks.length >= 100 &&
                              !selectedBooks.includes(book.id) &&
                              !invalidBooks)
                          "
                          @update:model-value="
                            selectBook(book.id, $event === true)
                          "
                        />
                        <FieldLabel
                          :for="'replace-' + book.id"
                          class="wrap-anywhere"
                          >{{ book.name }}</FieldLabel
                        >
                      </Field>
                    </div>
                  </DialogBody>
                </PopoverContent>
              </Popover>
              <FieldError v-if="invalidRange" id="replace-books-error">{{
                invalidBooks
                  ? "当前选择包含只读或失效文集，请重新选择范围。"
                  : "最多指定 100 本文集。"
              }}</FieldError>
            </Field>
            <Button
              class="max-md:col-span-2 md:mt-8"
              type="submit"
              :disabled="!books.length || locked || !!approvals.size"
              >{{
                loading ? "正在预览…" : result ? "重新预览" : "预览差异"
              }}</Button
            >
          </form>
          <FormError kind="review" :message="problem" />
          <LoadError
            v-if="previewError"
            :error="previewError"
            :loading="locked"
            @retry="preview(previewPage)"
          />
          <template v-if="result?.items.length && current">
            <Separator />
            <div
              class="flex min-h-8 shrink-0 flex-wrap items-center gap-2 text-sm"
            >
              <span
                >本页已确认 {{ pending.length }} /
                {{ result.items.length }} 篇</span
              >
              <Button
                v-if="!processed || approvals.size"
                size="sm"
                variant="ghost"
                :disabled="saving || !approvals.size"
                @click="approvals.clear()"
                >清除确认</Button
              >
              <Button
                v-if="totalPages > 1 && processed"
                class="ml-auto"
                variant="outline"
                size="sm"
                :disabled="locked || !!approvals.size"
                @click="preview()"
                >刷新剩余文档</Button
              >
            </div>
            <div v-if="!wide" class="min-w-0">
              <OptionSelect
                class="w-full"
                aria-label="待核对文档"
                :model-value="active"
                :disabled="saving"
                @update:model-value="active = Number($event)"
              >
                <SelectItem
                  v-for="(item, index) in result.items"
                  :key="candidateKey(item)"
                  :value="index"
                >
                  {{ approvals.has(candidateKey(item)) ? "已核对 · " : ""
                  }}{{ item.title }} · {{ item.bookName }} ·
                  {{
                    states.get(candidateKey(item)) ||
                    (item.blocked ? "不可替换" : item.count + " 处")
                  }}
                </SelectItem>
              </OptionSelect>
            </div>
          </template>
          <Empty v-else-if="result"
            ><EmptyHeader
              ><EmptyTitle>没有可替换的内容</EmptyTitle
              ><EmptyDescription
                >只检查可编辑文档的最新版本，请核对大小写和文集范围。</EmptyDescription
              ></EmptyHeader
            ></Empty
          >
          <template v-else-if="loading && pager">
            <Separator />
            <Skeleton class="h-8 w-52" />
            <Skeleton v-if="!wide" class="h-9" />
          </template>
          <div v-else-if="loading" role="status">
            <span class="sr-only">正在预览差异…</span>
            <Skeleton class="h-5 w-2/3" />
          </div>
          <p
            v-else-if="!problem && !previewError"
            class="text-sm text-muted-foreground"
          >
            预览不会写入文档。保存后可从文档的版本历史恢复。
          </p>
        </div></DialogBody
      >
      <ListPagination
        v-if="pager"
        v-bind="pager"
        :sizes="[5, 10, 20]"
        :disabled="locked || !!approvals.size"
        @page="$event !== result?.page && preview($event)"
        @size="preview(1, $event)"
      />
      <template v-if="loading && pager">
        <div role="status" class="min-h-[min(8rem,22dvh)] flex-1">
          <span class="sr-only">正在预览差异…</span>
          <Skeleton class="h-full" />
        </div>
        <Separator />
        <Skeleton class="h-16 shrink-0 sm:h-9" />
      </template>
      <template v-else-if="result?.items.length && current">
        <div
          class="grid min-h-[min(8rem,22dvh)] flex-1 grid-cols-1 grid-rows-[minmax(0,1fr)] gap-4 md:grid-cols-[16rem_minmax(0,1fr)]"
        >
          <DialogBody v-if="wide">
            <nav
              aria-label="待核对文档"
              class="grid min-w-0 grid-cols-1 content-start gap-1 p-1"
            >
              <Button
                v-for="(item, index) in result.items"
                :key="candidateKey(item)"
                :disabled="saving"
                :aria-pressed="active === index"
                :variant="active === index ? 'secondary' : 'ghost'"
                class="h-auto min-w-0 justify-start py-2 text-left"
                @click="active = index"
              >
                <Check v-if="approvals.has(candidateKey(item))" /><FileText
                  v-else
                />
                <span class="grid min-w-0 gap-1">
                  <span class="truncate">{{ item.title }}</span>
                  <span
                    class="truncate text-xs font-normal text-muted-foreground"
                    >{{ item.bookName }} ·
                    {{
                      states.get(candidateKey(item)) ||
                      (item.blocked ? "不可替换" : item.count + " 处")
                    }}</span
                  >
                </span>
              </Button>
            </nav></DialogBody
          >
          <DialogBody :key="candidateKey(current)">
            <div v-motion:document class="pr-2">
              <ChangeReview :item="current" :rule="rule" />
            </div>
          </DialogBody>
        </div>
        <Separator />
        <div
          class="grid shrink-0 grid-cols-1 items-center gap-2 sm:grid-cols-[minmax(0,1fr)_auto]"
        >
          <div class="min-h-5 min-w-0">
            <span
              v-if="states.has(candidateKey(current))"
              class="text-sm"
              role="status"
              >{{ states.get(candidateKey(current)) }}</span
            >
            <Field
              v-else-if="current.token && !current.blocked"
              orientation="horizontal"
              class="w-fit max-w-full"
            >
              <Checkbox
                :key="candidateKey(current)"
                id="approve-document"
                :disabled="saving || stale"
                :model-value="approvals.has(candidateKey(current))"
                @update:model-value="review(current, $event === true)"
              />
              <FieldLabel for="approve-document"
                >已核对本篇，确认{{ rule.replace ? "替换" : "删除" }}
                {{ current.count }} 处</FieldLabel
              >
            </Field>
          </div>
          <Button
            class="w-40 justify-self-end tabular-nums"
            :disabled="locked || !pending.length"
            @click="apply"
            >{{
              saving
                ? "保存中…"
                : pending.length
                  ? "保存 " + pending.length + " 篇草稿"
                  : "保存已确认的草稿"
            }}</Button
          >
        </div>
      </template>
    </DialogLayout>
  </Dialog>
</template>
