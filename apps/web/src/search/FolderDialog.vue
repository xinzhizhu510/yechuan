<script setup lang="ts">
import DialogBody from "@/components/DialogBody.vue";
import DialogLayout from "@/components/DialogLayout.vue";
import { computed, nextTick, onScopeDispose, ref, watch } from "vue";
import { Trash2 } from "@lucide/vue";
import { toast } from "@/lib/feedback";
import {
  Dialog,
  DialogHeader,
  DialogDescription,
  DialogFooter,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  Field,
  FieldLabel,
  FieldDescription,
  FieldError,
} from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import BookScope from "./BookScope.vue";
import FormError from "@/components/FormError.vue";
import { ApiError, message, writeResultUnknown, type Book } from "@/api";
import {
  searchPath,
  conditionOf,
  type Condition,
  type SmartFolder,
} from "./model";
import { searchApi } from "./api";
const props = defineProps<{
  editing?: SmartFolder;
  query: Condition;
  books: Book[];
  stale?: boolean;
}>();
const emit = defineEmits<{ changed: [id: string]; refresh: [] }>();
const opened = defineModel<boolean>("open", { required: true });
const name = ref(""),
  text = ref(""),
  bookId = ref("");
const busy = ref(false),
  deleting = ref(false);
const condition = computed(() =>
  conditionOf({ text: text.value, bookId: bookId.value }),
);
const path = computed(() => searchPath(condition.value, 1, 1));
const nameTouched = ref(false),
  ruleTouched = ref(false);
const form = ref<HTMLFormElement>();
const conflict = ref("");
const nameError = ref(""),
  ruleError = ref("");
watch(name, () => (nameError.value = ""));
watch(text, () => (ruleError.value = ""));
const nameMessage = computed(() => {
  if (Array.from(name.value.trim()).length > 64)
    return "文件夹名称不能超过 64 个字符。";
  return (
    nameError.value ||
    (nameTouched.value && !name.value.trim() ? "请填写文件夹名称。" : "")
  );
});
const ruleMessage = computed(() => {
  if (Array.from(condition.value.text).length > 256)
    return "搜索条件不能超过 256 个字符。";
  return (
    ruleError.value ||
    (ruleTouched.value && !path.value ? "请至少输入一个搜索关键词。" : "")
  );
});
const invalidName = computed(() => !!nameMessage.value);
const invalidRule = computed(() => !!ruleMessage.value);
const available = computed(() => props.books.filter((b) => !b.deleted));
const allowed = computed(
  () => !bookId.value || available.value.some((b) => b.id === bookId.value),
);
let pending: AbortController | undefined;
function fill(item: Condition) {
  text.value = item.text;
  bookId.value = item.bookId;
}
watch(
  opened,
  (show) => {
    if (!show) {
      pending?.abort();
      return;
    }
    name.value = props.editing?.name ?? "";
    nameError.value = ruleError.value = "";
    nameTouched.value = ruleTouched.value = false;
    fill(props.editing ?? props.query);
    busy.value = deleting.value = false;
    conflict.value = "";
  },
  { immediate: true },
);
onScopeDispose(() => pending?.abort());
async function focusInvalid() {
  await nextTick();
  form.value?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
}
async function save() {
  if (busy.value || props.stale || conflict.value || !opened.value) return;
  if (!deleting.value) {
    nameTouched.value = ruleTouched.value = true;
    if (invalidName.value || invalidRule.value || !allowed.value) {
      return focusInvalid();
    }
  }
  const existing = props.editing;
  let writing = false;
  pending = new AbortController();
  const { signal } = pending;
  busy.value = true;
  try {
    let result: { id: string };
    if (existing && deleting.value) {
      writing = true;
      result = await searchApi.removeFolder(existing, signal);
    } else {
      // 先交给搜索服务检查语法。允许当前没有命中的动态条件。
      const input = { name: name.value.trim(), ...condition.value };
      await searchApi.results(path.value, signal);
      if (signal.aborted || props.stale || !allowed.value) return;
      writing = true;
      result = await searchApi.saveFolder(input, existing, signal);
    }
    if (signal.aborted) return;
    toast.success(deleting.value ? "智能文件夹已删除" : "智能文件夹已保存");
    emit("changed", result.id);
    opened.value = false;
  } catch (e) {
    if (signal.aborted) return;
    if (e instanceof ApiError && !deleting.value) {
      // 重名与并发修改都返回 409。重名允许在原表单修改，版本冲突不能覆盖。
      if (["folder_name_taken", "invalid_folder_name"].includes(e.code)) {
        nameError.value = message(e);
        return;
      }
      if (["invalid_search", "invalid_folder_query"].includes(e.code)) {
        ruleError.value = message(e);
        return;
      }
    }
    if (writing && writeResultUnknown(e)) {
      // 写入可能已经生效。先让侧栏核对最新规则，不能直接重复新建或删除。
      deleting.value = false;
      conflict.value = "操作结果尚未确认，请关闭后在智能文件夹列表中核对。";
      emit("refresh");
      return;
    }
    if (
      writing &&
      existing &&
      e instanceof ApiError &&
      ([403, 404].includes(e.status) || e.code === "folder_conflict")
    ) {
      deleting.value = false;
      conflict.value = message(e) + " 请保留所需修改，关闭后重新打开最新规则。";
    } else if (!(e instanceof ApiError && e.status === 401))
      toast.error(message(e));
    if (e instanceof ApiError && [0, 403, 404, 409].includes(e.status))
      emit("refresh");
  } finally {
    if (!signal.aborted) {
      busy.value = false;
      if (nameError.value || ruleError.value) void focusInvalid();
    }
  }
}
watch(
  deleting,
  (confirming) => {
    if (opened.value)
      form.value
        ?.querySelector<HTMLElement>(
          confirming ? "#folder-cancel" : "#folder-name",
        )
        ?.focus();
  },
  { flush: "post" },
);
function dismiss() {
  if (busy.value) return;
  if (deleting.value) deleting.value = false;
  else opened.value = false;
}
</script>
<template>
  <Dialog :open="opened" @update:open="!busy && (opened = $event)">
    <DialogLayout size="form" :show-close-button="!busy">
      <DialogHeader>
        <DialogTitle>{{
          deleting
            ? "删除智能文件夹"
            : editing
              ? "编辑智能文件夹"
              : "新建智能文件夹"
        }}</DialogTitle>
        <DialogDescription v-if="!deleting"
          >仅自己可见。每次打开都会根据最新权限和内容重新搜索。</DialogDescription
        >
      </DialogHeader>
      <form
        ref="form"
        novalidate
        class="flex min-h-0 min-w-0 flex-auto flex-col gap-4 [@media(max-height:540px)]:gap-2"
        @submit.prevent="save"
      >
        <DialogBody v-if="deleting" class="flex-1">
          <DialogDescription class="wrap-anywhere"
            >确认删除「{{
              editing?.name
            }}」？只删除搜索规则，文档和目录不受影响。</DialogDescription
          >
        </DialogBody>
        <DialogBody v-else class="flex-1"
          ><div class="grid min-w-0 gap-5 p-1">
            <Field :data-invalid="invalidName">
              <FieldLabel for="folder-name">文件夹名称</FieldLabel>
              <Input
                id="folder-name"
                v-model="name"
                :aria-invalid="invalidName"
                :aria-describedby="
                  invalidName ? 'folder-name-error' : undefined
                "
                @blur="nameTouched = true"
                maxlength="128"
                placeholder="例如，组件开发指南"
                :disabled="busy"
                required
              />
              <FieldError v-if="invalidName" id="folder-name-error">{{
                nameMessage
              }}</FieldError>
            </Field>
            <Field :data-invalid="invalidRule">
              <div class="flex items-center justify-between gap-2">
                <FieldLabel for="folder-rule">搜索条件</FieldLabel>
                <Button
                  v-if="editing && query.text"
                  type="button"
                  variant="outline"
                  size="sm"
                  :disabled="busy"
                  @click="fill(query)"
                  >使用当前搜索</Button
                >
              </div>
              <Input
                id="folder-rule"
                v-model="text"
                :aria-invalid="invalidRule"
                aria-describedby="folder-rule-note"
                @blur="ruleTouched = true"
                maxlength="512"
                placeholder="例如，kind:doc 组件"
                :disabled="busy"
                required
              />
              <FieldError v-if="invalidRule" id="folder-rule-note">{{
                ruleMessage
              }}</FieldError>
              <FieldDescription v-else id="folder-rule-note"
                >沿用搜索框语法，至少输入一个关键词。</FieldDescription
              >
            </Field>
            <Field>
              <FieldLabel for="folder-book">文集范围</FieldLabel>
              <BookScope
                id="folder-book"
                :disabled="busy"
                :books="available"
                v-model="bookId"
                :aria-invalid="!allowed"
                :aria-describedby="!allowed ? 'folder-book-error' : undefined"
              />
              <FieldError v-if="!allowed" id="folder-book-error"
                >请重新选择文集。</FieldError
              >
            </Field>
          </div></DialogBody
        >
        <FormError kind="review" :message="conflict" />
        <Button
          v-if="stale"
          type="button"
          variant="outline"
          size="sm"
          @click="emit('refresh')"
          >重新加载</Button
        >
        <DialogFooter class="grid grid-cols-2 sm:flex">
          <Button
            v-if="editing && !deleting"
            class="col-span-2 sm:mr-auto"
            type="button"
            variant="ghost"
            :disabled="busy || stale || !!conflict"
            @click="deleting = true"
            ><Trash2 />删除文件夹</Button
          >
          <Button
            id="folder-cancel"
            type="button"
            variant="outline"
            :disabled="busy"
            @click="dismiss"
            >取消</Button
          >
          <Button
            type="submit"
            class="sm:min-w-26"
            :variant="deleting ? 'destructive' : 'default'"
            :disabled="busy || stale || !!conflict"
            >{{ deleting ? "确认删除" : "保存文件夹" }}</Button
          >
        </DialogFooter>
      </form>
    </DialogLayout>
  </Dialog>
</template>
