<script setup lang="ts">
import InlinePager from "@/components/InlinePager.vue";
import { ScrollArea } from "@/components/ui/scroll-area";
import { Skeleton } from "@/components/ui/skeleton";
import { watch } from "vue";
import { toast } from "@/lib/feedback";
import { Plus, Search, X } from "@lucide/vue";
import { get, type Book, type Member } from "@/api";
import { useServerPagination } from "@/composables/useServerPagination";
import { bookApi } from "@/team/api";
import { roles } from "@/team/team";
import { Button } from "@/components/ui/button";
import IconButton from "@/components/IconButton.vue";
import LoadError from "@/components/LoadError.vue";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Field,
  FieldLabel,
  FieldDescription,
  FieldError,
} from "@/components/ui/field";
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from "@/components/ui/input-group";
const props = defineProps<{ book: Book; busy: boolean; invalid: boolean }>();
const emit = defineEmits<{ unavailable: [value: boolean] }>();
const names = defineModel<string[]>({ required: true });
const {
  keyword,
  rows,
  page,
  pageCount,
  changePage,
  loading,
  unavailable,
  refreshError,
  error,
  load,
  search,
  reset,
} = useServerPagination<Member>(
  () => bookApi.membersPath(props.book.id),
  get,
  (msg) => toast.error(msg),
  () => props.book.version,
);
// 刷新失败时保留已选成员，等最新授权列表可用后再允许创建链接。
watch(unavailable, (value) => emit("unavailable", value), { immediate: true });
function select(name: string, checked: boolean) {
  if (props.busy || !name || (checked && unavailable.value)) return;
  if (checked) {
    if (!names.value.includes(name) && names.value.length < 100)
      names.value = [...names.value, name];
  } else names.value = names.value.filter((n) => n !== name);
}
function enter(event: KeyboardEvent) {
  if (event.isComposing || event.keyCode === 229) return;
  event.preventDefault();
  if (!props.busy && !loading.value) void search();
}
</script>
<template>
  <Field :data-invalid="invalid">
    <FieldLabel for="share-member"
      >指定成员 · 已选 {{ names.length }} / 100</FieldLabel
    >
    <div class="flex flex-wrap gap-2">
      <InputGroup class="min-w-32 flex-1">
        <InputGroupInput
          id="share-member"
          :aria-invalid="invalid"
          :aria-describedby="invalid ? 'share-members-error' : undefined"
          v-model="keyword"
          maxlength="64"
          placeholder="查找文集成员"
          :disabled="busy"
          autocomplete="off"
          @keydown.enter="enter"
        />
        <InputGroupAddon><Search /></InputGroupAddon>
        <InputGroupAddon v-if="keyword && !busy" align="inline-end">
          <IconButton type="button" label="清空账号关键词" @click="keyword = ''"
            ><X
          /></IconButton>
        </InputGroupAddon>
      </InputGroup>
      <Button
        type="button"
        variant="outline"
        :disabled="busy || loading"
        @click="search"
        >搜索</Button
      >
      <Button
        type="button"
        variant="outline"
        :disabled="busy || loading"
        @click="reset"
        >重置</Button
      >
      <Button
        v-if="book.visibility === 'team'"
        type="button"
        variant="outline"
        :disabled="
          busy || unavailable || !keyword.trim() || names.length >= 100
        "
        @click="
          select(keyword.trim(), true);
          keyword = '';
        "
        ><Plus />按账号添加</Button
      >
    </div>
    <!-- 名单变化不能挤动待选复选框或翻页入口。 -->
    <div class="flex min-w-0 flex-col gap-2 sm:flex-row sm:items-center">
      <div class="flex h-10 min-w-0 items-center sm:flex-1">
        <FieldError v-if="invalid" id="share-members-error"
          >请至少选择一位成员。</FieldError
        >
        <ScrollArea
          v-else-if="names.length"
          orientation="horizontal"
          viewport-label="已选成员"
          class="min-w-0 flex-1"
          ><div class="flex w-max gap-1 px-1 py-1">
            <Button
              v-for="name in names"
              :key="name"
              type="button"
              variant="secondary"
              size="sm"
              :disabled="busy"
              :aria-label="'移除 ' + name"
              @click="select(name, false)"
              ><span class="max-w-40 truncate">{{ name }}</span
              ><X
            /></Button></div
        ></ScrollArea>
        <FieldDescription v-else>尚未选择成员</FieldDescription>
      </div>
      <InlinePager
        :page="page"
        :page-count="pageCount"
        :disabled="busy || unavailable"
        :loading="loading && !rows.length"
        @page="changePage"
      />
    </div>
    <div class="grid grid-cols-1 gap-2 p-1 sm:grid-cols-2">
      <Field
        v-for="row in rows"
        :key="row.id"
        orientation="horizontal"
        class="min-w-0"
      >
        <Checkbox
          :id="'share-user-' + row.id"
          :model-value="names.includes(row.name)"
          :disabled="
            busy ||
            unavailable ||
            (!names.includes(row.name) && names.length >= 100)
          "
          @update:model-value="select(row.name, $event === true)"
        />
        <FieldLabel :for="'share-user-' + row.id" class="min-w-0"
          ><span class="truncate">{{ row.name }}</span
          ><span class="shrink-0 text-xs text-muted-foreground">{{
            roles[row.role]
          }}</span></FieldLabel
        >
      </Field>
      <LoadError
        v-if="error"
        class="sm:col-span-2"
        :error="error"
        :loading="busy || loading"
        @retry="load"
      />
      <div
        v-else-if="refreshError"
        class="flex flex-wrap items-center gap-2 sm:col-span-2"
      >
        <Button
          type="button"
          variant="outline"
          size="sm"
          :disabled="busy || loading"
          @click="load"
          >重新加载</Button
        >
      </div>
      <div
        v-else-if="!rows.length && loading"
        role="status"
        class="sm:col-span-2"
      >
        <span class="sr-only">正在加载账号…</span>
        <Skeleton class="h-5 w-full" />
      </div>
      <span
        v-else-if="!rows.length"
        role="status"
        class="text-sm text-muted-foreground"
        >没有匹配的账号</span
      >
    </div>
    <FieldDescription
      >仅限已选账号登录后访问，成员仍须有文集阅读权限。{{
        book.visibility === "team"
          ? "全员可读时，可按完整团队账号添加其他成员。"
          : ""
      }}</FieldDescription
    >
  </Field>
</template>
