<script setup lang="ts">
import ActionLabel from "@/components/ActionLabel.vue";
import DialogBody from "@/components/DialogBody.vue";
import DialogLayout from "@/components/DialogLayout.vue";
import { computed, nextTick, ref, shallowRef, watch } from "vue";
import { toast } from "@/lib/feedback";
import AccountTable from "@/components/AccountTable.vue";
import { bookApi } from "./api";
import {
  ApiError,
  message,
  transientFailure,
  type Book,
  type Member,
  type Role,
} from "@/api";
import {
  AlertDialog,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogCancel,
} from "@/components/ui/alert-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Field,
  FieldLabel,
  FieldError,
  FieldDescription,
} from "@/components/ui/field";
import OptionSelect from "@/components/OptionSelect.vue";
import { SelectItem } from "@/components/ui/select";
import { Input } from "@/components/ui/input";

import { Separator } from "@/components/ui/separator";

import { roles, useSubmit } from "./team";

const props = defineProps<{ book: Book; stale?: boolean }>();
const emit = defineEmits<{
  refresh: [previous?: number];
  busy: [value: boolean];
}>();
const { busy, submit } = useSubmit((reason) => {
  if (reason instanceof ApiError) {
    if (reason.status === 401) return;
    if (
      !editing.value &&
      ["user_not_found", "member_exists"].includes(reason.code)
    ) {
      invalid.value = reason.message;
      void nextTick(() => document.getElementById("member")?.focus());
      return;
    }
    if (transientFailure(reason) || [403, 404, 409].includes(reason.status))
      emit("refresh");
  }
  toast.error(message(reason));
});
watch(busy, (value) => emit("busy", value), { flush: "sync" });
const editing = shallowRef<Member>(),
  removing = shallowRef<Member | null>(null);
const name = ref(""),
  invalid = ref(""),
  role = ref<Exclude<Role, "owner">>("reader");
const owner = computed(() => props.book.role === "owner");
const endpoint = computed(() => bookApi.membersPath(props.book.id));
const waiting = ref<number>();
const unavailable = ref(true);
const saving = computed(
  () => !!props.stale || busy.value || waiting.value === props.book.version,
);
// 私有和归档文集仍可按授权查询成员，禁止添加、改角色和移除。
const readOnly = computed(
  () => props.book.archived || props.book.visibility === "private",
);
const blocked = computed(
  () => readOnly.value || saving.value || unavailable.value,
);
watch(unavailable, (value) => {
  if (value && editing.value) start();
  if (value) removing.value = null;
});
function editable(m: Member) {
  return (
    !readOnly.value && m.role !== "owner" && (owner.value || m.role !== "admin")
  );
}
function start(m?: Member) {
  if (m?.role === "owner") return;
  editing.value = m;
  name.value = m?.name ?? "";
  role.value = m?.role ?? "reader";
  invalid.value = "";
  if (m) void nextTick(() => document.getElementById("role")?.focus());
}
function update(target: string, desired: Exclude<Role, "owner"> | "remove") {
  if (!target.trim()) {
    invalid.value = "请输入已有账号名。";
    void nextTick(() => document.getElementById("member")?.focus());
    return;
  }
  if (blocked.value) return;
  removing.value = null;
  submit(async (signal) => {
    const version = props.book.version;
    await bookApi.member(
      props.book.id,
      {
        name: target.trim(),
        role: desired,
        version,
        expectNew: !editing.value && desired !== "remove",
      },
      signal,
    );
    if (signal.aborted) return;
    waiting.value = version;
    start();
    emit("refresh", version);
    toast.success(desired === "remove" ? "成员角色已移除" : "成员角色已保存");
  });
}
</script>
<template>
  <div
    class="flex min-h-0 flex-1 flex-col gap-3 [@media(max-height:540px)]:gap-2"
  >
    <FieldDescription>{{
      book.archived
        ? "文集已归档，可查询现有成员和角色。"
        : book.visibility === "private"
          ? "如需添加成员，请先在「基本信息」将可见范围改为「指定成员」或「全体成员」并保存。"
          : book.visibility === "team"
            ? "所有团队成员默认可读。移除角色后仍可阅读已发布的文档。"
            : "只有下列成员可访问本文集。"
    }}</FieldDescription>
    <form
      v-if="!readOnly"
      class="grid shrink-0 grid-cols-[minmax(0,1fr)_auto] items-start gap-2 sm:grid-cols-[minmax(0,1fr)_6rem_auto_auto]"
      @submit.prevent="update(name, role)"
      novalidate
    >
      <Field class="min-w-0" :data-invalid="!!invalid">
        <Input
          id="member"
          v-model="name"
          required
          aria-label="团队账号"
          :disabled="!!editing || blocked"
          maxlength="64"
          autocomplete="off"
          placeholder="输入已有账号名"
          :aria-invalid="!!invalid"
          :aria-describedby="invalid ? 'member-error' : undefined"
          @input="invalid = ''"
        />
        <FieldError v-if="invalid" id="member-error">{{ invalid }}</FieldError>
      </Field>
      <Field class="min-w-0">
        <FieldLabel for="role" class="sr-only">角色</FieldLabel>
        <OptionSelect id="role" v-model="role" :disabled="blocked"
          ><SelectItem value="reader">阅读者</SelectItem
          ><SelectItem value="editor">编辑者</SelectItem
          ><SelectItem v-if="owner" value="admin"
            >管理员</SelectItem
          ></OptionSelect
        ></Field
      >
      <Button type="submit" :disabled="blocked"
        ><ActionLabel
          :busy="!!busy"
          busy-label="保存中…"
          :label="editing ? '更新角色' : '添加成员'"
      /></Button>
      <Button
        :class="{ invisible: !editing }"
        type="button"
        variant="ghost"
        :disabled="busy || !editing"
        @click="start()"
        >取消</Button
      >
    </form>
    <Separator />
    <!-- @vue-generic {Member} -->
    <AccountTable
      :path="endpoint"
      :revision="book.version"
      :busy="saving"
      @unavailable="unavailable = $event"
      :action="readOnly ? '' : '操作'"
    >
      <template #role="{ row }"
        ><Badge variant="secondary">{{ roles[row.role] }}</Badge></template
      >
      <template #actions="{ row, disabled }"
        ><template v-if="editable(row)">
          <Button
            size="sm"
            variant="outline"
            :disabled="disabled"
            :aria-label="'编辑 ' + row.name + ' 的角色'"
            @click="start(row)"
            >编辑</Button
          >
          <Button
            size="sm"
            variant="ghost"
            :disabled="disabled"
            :aria-label="'移除 ' + row.name + ' 的角色'"
            @click="removing = row"
            >移除</Button
          ></template
        ></template
      >
    </AccountTable>
    <AlertDialog
      :open="!!removing"
      @update:open="
        (show) => {
          if (!show) removing = null;
        }
      "
    >
      <DialogLayout confirmation>
        <AlertDialogHeader>
          <AlertDialogTitle class="wrap-anywhere"
            >移除文集角色？</AlertDialogTitle
          >
        </AlertDialogHeader>
        <DialogBody
          ><AlertDialogDescription class="wrap-anywhere"
            >移除后，{{ removing?.name }} 将{{
              book.visibility === "team" ? "仅能阅读" : "无法访问"
            }}「{{ book.name }}」{{
              book.visibility === "team" ? "已发布的文档" : ""
            }}。</AlertDialogDescription
          ></DialogBody
        >
        <AlertDialogFooter>
          <AlertDialogCancel>取消</AlertDialogCancel>
          <Button
            variant="destructive"
            :disabled="blocked"
            @click="removing && update(removing.name, 'remove')"
            >确认移除</Button
          >
        </AlertDialogFooter>
      </DialogLayout>
    </AlertDialog>
  </div>
</template>
