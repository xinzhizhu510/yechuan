<script setup lang="ts">
import ActionLabel from "@/components/ActionLabel.vue";
import { computed, nextTick, ref, useId, useTemplateRef, watch } from "vue";
import {
  ArrowLeft,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  MessageSquare,
  RefreshCw,
  X,
} from "@lucide/vue";
import FormError from "@/components/FormError.vue";
import IconButton from "@/components/IconButton.vue";
import LoadError from "@/components/LoadError.vue";
import { Button } from "@/components/ui/button";
import { ButtonGroup } from "@/components/ui/button-group";
import { Empty, EmptyDescription } from "@/components/ui/empty";
import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
} from "@/components/ui/field";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
} from "@/components/ui/dropdown-menu";
import { ScrollArea } from "@/components/ui/scroll-area";
import OptionSelect from "@/components/OptionSelect.vue";
import { SelectItem } from "@/components/ui/select";
import { Separator } from "@/components/ui/separator";
import { Skeleton } from "@/components/ui/skeleton";
import { Spinner } from "@/components/ui/spinner";
import { Textarea } from "@/components/ui/textarea";
import { vMotion } from "@/lib/motion";
import CommentEntry from "./CommentEntry.vue";
import CommentSource from "./CommentSource.vue";
import { useComments, type CommentContext } from "./useComments";

const props = defineProps<CommentContext>();
const emit = defineEmits<{ invalidate: [] }>();
const {
  scope,
  state,
  version,
  editor,
  visible,
  thread,
  selected,
  active,
  unavailable,
  blocked,
  canManage,
  draft,
  needsSource,
  waitingSave,
  readOnly,
  saving,
  pagination,
  pageCount,
  history: revisions,
  historyScope,
  historyVersion,
  filterHistory,
  loadHistory,
  threads,
  replies,
  reload,
  filter,
  openThread,
  back,
  turn,
  resize,
  submit,
  revoke,
} = useComments(props, () => emit("invalidate"));

const scopes = { internal: "内部讨论", published: "发布版", all: "全部历史" };
const statuses = { all: "全部", open: "讨论中", resolved: "已解决" };
const id = useId();
const content = ref<HTMLElement>();
const area = useTemplateRef<InstanceType<typeof ScrollArea>>("area");
const count = computed(() => Array.from(draft.value.content.trim()).length);
const cannotSubmit = computed(
  () =>
    blocked.value ||
    draft.value.verify ||
    needsSource.value ||
    waitingSave.value ||
    readOnly.value,
);
const sourceBlocked = computed(
  () =>
    props.stale || !!saving.value || active.value.stale || !active.value.data,
);
const showForm = computed(
  () => !readOnly.value && (!!active.value.data || !!draft.value.content),
);
let savedTop = 0;
const viewport = computed(() => area.value?.viewport);
function focusStart() {
  void nextTick(() => {
    if (viewport.value) viewport.value.scrollTop = 0;
    content.value?.focus({ preventScroll: true });
  });
}
function show(id: string) {
  if (blocked.value) return;
  savedTop = viewport.value?.scrollTop ?? 0;
  void openThread(id);
  focusStart();
}
function returnToList() {
  const previous = selected.value;
  back();
  void nextTick(() => {
    if (viewport.value) viewport.value.scrollTop = savedTop;
    const target =
      document.getElementById(id + "-" + previous) ?? content.value;
    target?.focus({ preventScroll: true });
  });
}
function go(page: number) {
  void turn(page);
  focusStart();
}
function changeSize(size: number) {
  void resize(size);
  focusStart();
}
function choose(next: unknown, status: unknown) {
  if (next !== "all" && next !== "internal" && next !== "published") return;
  if (status !== "all" && status !== "open" && status !== "resolved") return;
  void filter(next, status);
  if (viewport.value) viewport.value.scrollTop = 0;
}
function sourceExpired(denied?: boolean) {
  if (denied) return revoke();
  if (!selected.value) {
    draft.value.anchor = null;
    draft.value.needsReview = true;
    draft.value.reviewed = false;
  }
  emit("invalidate");
}
function reviewed() {
  draft.value.reviewed = true;
  draft.value.needsReview = false;
  if (!draft.value.verify) draft.value.problem = "";
}
function send() {
  if (cannotSubmit.value) return;
  const current = draft.value;
  current.invalid = !count.value
    ? "请输入内容。"
    : count.value > 2000
      ? "请输入不超过 2000 个字符。"
      : current.content.includes("\u0000")
        ? "内容不能包含空字符。"
        : "";
  if (!current.invalid) void submit(selected.value ? "reply" : "create");
}
function shortcut(event: KeyboardEvent) {
  if (
    event.isComposing ||
    event.key !== "Enter" ||
    !(event.metaKey || event.ctrlKey)
  )
    return;
  event.preventDefault();
  send();
}
watch(
  () => draft.value.invalid,
  (invalid) => {
    if (invalid) void nextTick(() => document.getElementById(id)?.focus());
  },
);
watch(
  () => draft.value.problem,
  (problem) => {
    if (problem)
      void nextTick(() =>
        document
          .getElementById(id + "-problem")
          ?.scrollIntoView({ block: "nearest" }),
      );
  },
);
</script>

<template>
  <section
    v-if="visible"
    class="flex min-h-0 min-w-0 flex-1 flex-col"
    aria-label="文档评论"
  >
    <header
      class="flex min-w-0 shrink-0 items-center justify-between gap-1 px-3 pt-1 pb-3"
    >
      <div v-if="selected" class="flex min-w-0 items-center gap-1">
        <IconButton
          label="返回讨论列表"
          :disabled="!!saving"
          @click="returnToList"
          ><ArrowLeft
        /></IconButton>
        <h3 class="truncate text-sm font-medium">讨论详情</h3>
      </div>
      <DropdownMenu v-else>
        <DropdownMenuTrigger as-child :disabled="!!saving || !!unavailable">
          <Button
            variant="outline"
            size="sm"
            class="min-w-0 flex-1 justify-between"
            :disabled="!!saving || !!unavailable"
            :aria-label="
              '筛选讨论，当前为' + scopes[scope] + '，' + statuses[state]
            "
          >
            <span class="truncate"
              >{{ scopes[scope] }} · {{ statuses[state] }}</span
            ><ChevronDown />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start">
          <template v-if="editor">
            <DropdownMenuLabel>讨论范围</DropdownMenuLabel>
            <DropdownMenuRadioGroup
              :model-value="scope"
              @update:model-value="choose($event, state)"
            >
              <DropdownMenuRadioItem value="internal"
                >内部讨论</DropdownMenuRadioItem
              >
              <DropdownMenuRadioItem v-if="doc.published" value="published"
                >发布版讨论</DropdownMenuRadioItem
              >
              <DropdownMenuRadioItem value="all"
                >全部历史</DropdownMenuRadioItem
              >
            </DropdownMenuRadioGroup>
            <DropdownMenuSeparator />
          </template>
          <DropdownMenuLabel>讨论状态</DropdownMenuLabel>
          <DropdownMenuRadioGroup
            :model-value="state"
            @update:model-value="choose(scope, $event)"
          >
            <DropdownMenuRadioItem
              v-for="(label, key) in statuses"
              :key="key"
              :value="key"
              >{{ label }}</DropdownMenuRadioItem
            >
          </DropdownMenuRadioGroup>
        </DropdownMenuContent>
      </DropdownMenu>
      <IconButton
        label="刷新评论"
        :disabled="!!saving || active.loading"
        @click="reload"
      >
        <Spinner v-if="active.loading && active.data" /><RefreshCw v-else />
      </IconButton>
    </header>
    <Separator />
    <ScrollArea
      ref="area"
      viewport-label="评论内容"
      class="min-h-0 min-w-0 flex-1 overflow-hidden [&>[data-slot=scroll-area-viewport]]:overscroll-contain"
    >
      <div
        ref="content"
        v-motion:document.change="thread?.id"
        tabindex="-1"
        class="grid min-w-0 gap-3 p-3 text-sm wrap-anywhere"
        :aria-busy="active.loading"
      >
        <div
          v-if="!selected && editor && scope === 'all' && !unavailable"
          class="flex min-w-0 flex-wrap items-center gap-1.5"
        >
          <OptionSelect
            :model-value="historyScope"
            aria-label="历史讨论范围"
            :disabled="!!saving || stale"
            @update:model-value="filterHistory($event, historyVersion)"
          >
            <SelectItem value="all">全部范围</SelectItem>
            <SelectItem value="internal">仅内部</SelectItem>
            <SelectItem value="published">仅发布版</SelectItem>
          </OptionSelect>
          <OptionSelect
            :model-value="historyVersion"
            aria-label="历史文档版本"
            :disabled="
              !!saving ||
              stale ||
              revisions.loading ||
              revisions.stale ||
              !revisions.data
            "
            @update:model-value="filterHistory(historyScope, Number($event))"
          >
            <SelectItem :value="0">全部版本</SelectItem>
            <SelectItem
              v-for="item in revisions.data"
              :key="item.version"
              :value="item.version"
            >
              v{{ item.version }}
            </SelectItem>
          </OptionSelect>
          <LoadError
            v-if="revisions.error"
            :error="revisions.error"
            @retry="loadHistory"
          />
          <Button
            v-else-if="revisions.stale"
            size="sm"
            variant="outline"
            :disabled="revisions.loading"
            @click="loadHistory"
          >
            重新加载版本
          </Button>
        </div>
        <LoadError
          v-if="unavailable || active.error"
          :error="unavailable || active.error"
          :loading="active.loading"
          @retry="reload"
        />
        <div v-else-if="active.loading && !active.data" role="status">
          <span class="sr-only">正在加载评论…</span>
          <Skeleton class="h-5 w-2/3" />
        </div>
        <template v-if="!unavailable">
          <p v-if="book.archived" class="text-muted-foreground">
            文集已归档，评论只读。
          </p>
          <FieldDescription v-if="!selected">
            <template v-if="scope === 'all'"
              >{{
                historyVersion
                  ? "查看 v" + historyVersion + " 的可见讨论。"
                  : "包含各版本的可见讨论。"
              }}<template v-if="!book.archived && state !== 'resolved'"
                >切换至当前版本可发起讨论。</template
              ></template
            >
            <template v-else
              >v{{ version }} ·
              {{
                scope === "internal"
                  ? "仅编辑成员可见。"
                  : "有阅读权的成员可见。"
              }}</template
            >
            <template v-if="!book.archived && state === 'resolved'"
              >查看全部状态可发起讨论。</template
            >
          </FieldDescription>

          <template v-if="thread">
            <CommentEntry :item="thread">
              <CommentSource
                :book="book"
                :doc="doc"
                :version="thread.documentVersion"
                :scope="thread.scope"
                :anchor="thread.anchor"
                :disabled="sourceBlocked"
                @invalidate="sourceExpired"
              />
              <Button
                v-if="!book.archived && canManage"
                variant="outline"
                size="sm"
                class="min-w-20"
                :disabled="blocked || draft.verify"
                @click="submit(thread.state === 'open' ? 'resolve' : 'reopen')"
              >
                {{ thread.state === "open" ? "解决" : "重新打开" }}
              </Button>
            </CommentEntry>
            <Separator />
            <h4 class="text-sm font-medium">{{ thread.replyCount }} 条回复</h4>
            <template v-for="reply in replies" :key="reply.id">
              <CommentEntry :item="reply" />
              <Separator />
            </template>
          </template>

          <div
            v-if="draft.problem"
            :id="id + '-problem'"
            class="grid min-w-0 gap-2"
          >
            <FormError kind="review" :message="draft.problem" />
            <Button
              v-if="draft.verify"
              variant="outline"
              size="sm"
              :disabled="blocked"
              @click="
                draft.verify = false;
                draft.problem = '';
              "
              >已核对最新内容</Button
            >
          </div>

          <form
            v-if="showForm"
            class="grid min-w-0 gap-2"
            novalidate
            @submit.prevent="send"
          >
            <div v-if="draft.anchor" class="flex min-w-0 items-start gap-1">
              <blockquote
                class="line-clamp-3 min-w-0 flex-1 border-l-2 pl-2 whitespace-pre-wrap text-muted-foreground"
              >
                {{ draft.anchor.quote }}
              </blockquote>
              <IconButton
                label="移除引文"
                type="button"
                :disabled="!!saving"
                @click="draft.anchor = null"
                ><X
              /></IconButton>
            </div>
            <Field :data-invalid="!!draft.invalid" class="min-w-0 gap-1.5">
              <div class="flex items-center justify-between gap-1">
                <FieldLabel :for="id">{{
                  selected ? "回复讨论" : "发起讨论"
                }}</FieldLabel>
                <span :id="id + '-count'" class="text-xs text-muted-foreground"
                  >{{ count }} / 2000</span
                >
              </div>
              <Textarea
                :id="id"
                v-model="draft.content"
                rows="3"
                required
                :disabled="!!saving"
                :placeholder="selected ? '输入回复…' : '写下你的看法…'"
                :aria-invalid="!!draft.invalid"
                :aria-describedby="id + (draft.invalid ? '-error' : '-count')"
                @input="draft.invalid = ''"
                aria-keyshortcuts="Control+Enter Meta+Enter"
                @keydown="shortcut"
              />
              <FieldError v-if="draft.invalid" :id="id + '-error'">{{
                draft.invalid
              }}</FieldError>
              <FieldDescription v-if="waitingSave"
                >请等待文档保存后再核对原文和发起讨论。</FieldDescription
              >
              <FieldDescription v-else-if="needsSource">{{
                draft.needsReview
                  ? "原文或引文已变化，请重新核对。"
                  : "请先核对发布版，避免发送草稿内容。"
              }}</FieldDescription>
              <FieldDescription v-else-if="thread?.scope === 'published'"
                >发布版回复，有阅读权的成员可见。</FieldDescription
              >
            </Field>
            <div class="flex flex-wrap items-center justify-between gap-2">
              <CommentSource
                v-if="!selected && scope !== 'all'"
                :book="book"
                :doc="doc"
                :version="version"
                :scope="scope"
                :anchor="draft.anchor"
                selectable
                :disabled="sourceBlocked || waitingSave"
                @select="draft.anchor = $event"
                @reviewed="reviewed"
                @invalidate="sourceExpired"
              />
              <Button
                type="submit"
                class="ml-auto"
                size="sm"
                :disabled="cannotSubmit"
              >
                <ActionLabel
                  :busy="!!saving"
                  busy-label="发送中…"
                  :label="selected ? '回复' : '发起'"
                />
              </Button>
            </div>
          </form>
          <FieldDescription
            v-else-if="thread?.state === 'resolved' && draft.content"
          >
            讨论已解决，未发送的回复仍保留。重新打开后可继续编辑。
          </FieldDescription>
          <template v-if="!selected && threads">
            <Empty v-if="!threads.length" role="status" class="p-2 md:p-2">
              <EmptyDescription>{{
                state === "all" && historyScope === "all" && !historyVersion
                  ? "还没有讨论"
                  : "没有符合条件的讨论"
              }}</EmptyDescription>
            </Empty>
            <template v-for="item in threads" :key="item.id">
              <Separator />
              <CommentEntry :item="item" compact>
                <Button
                  :id="id + '-' + item.id"
                  variant="outline"
                  size="sm"
                  :disabled="blocked"
                  :aria-label="
                    '查看 ' +
                    item.authorName +
                    ' 的讨论和 ' +
                    item.replyCount +
                    ' 条回复'
                  "
                  @click="show(item.id)"
                >
                  <MessageSquare />查看讨论 · {{ item.replyCount }}
                </Button>
              </CommentEntry>
            </template>
          </template>
        </template>
      </div>
    </ScrollArea>
    <footer
      v-if="active.stale || stale || pagination || active.loading"
      class="@container/pager flex min-h-12 shrink-0 flex-wrap items-center justify-between gap-1 px-2 py-1.5"
    >
      <Button
        v-if="active.stale || stale"
        variant="outline"
        size="sm"
        :disabled="active.loading || !!saving"
        @click="reload"
        >重新加载</Button
      >
      <template v-else-if="pagination">
        <span
          class="w-full text-xs text-muted-foreground tabular-nums @min-[18rem]/pager:w-auto @min-[18rem]/pager:min-w-0 @min-[18rem]/pager:flex-1"
          role="status"
          >共 {{ pagination.total }} 条<span v-if="pageCount > 1">
            · {{ pagination.page }} / {{ pageCount }}</span
          ></span
        >
        <OptionSelect
          :aria-label="selected ? '每页回复条数' : '每页讨论条数'"
          class="w-29"
          :model-value="pagination.pageSize"
          :disabled="blocked"
          @update:model-value="changeSize(Number($event))"
        >
          <SelectItem
            v-for="size in [10, 20, 50, 100]"
            :key="size"
            :value="size"
          >
            {{ size }} 条/页
          </SelectItem>
        </OptionSelect>
        <ButtonGroup aria-label="评论分页">
          <IconButton
            label="上一页"
            :disabled="blocked || pagination.page <= 1"
            @click="go(pagination.page - 1)"
            ><ChevronLeft
          /></IconButton>
          <IconButton
            label="下一页"
            :disabled="blocked || pagination.page >= pageCount"
            @click="go(pagination.page + 1)"
            ><ChevronRight
          /></IconButton>
        </ButtonGroup>
      </template>
      <div v-else class="h-14 @min-[18rem]/pager:h-9" />
    </footer>
  </section>
</template>
