<script setup lang="ts">
import ActionLabel from "@/components/ActionLabel.vue";
import { useSpaces } from "@/spaces/context";
import { label } from "@/spaces/model";
import DialogBody from "@/components/DialogBody.vue";
import DialogLayout from "@/components/DialogLayout.vue";
import { toast } from "@/lib/feedback";
import { computed, reactive, ref, shallowRef, watch } from "vue";
import { Archive, ArchiveRestore, Trash2, UserRoundCheck } from "@lucide/vue";
import { bookApi, type BookChange } from "./api";
import { ApiError, message, writeResultUnknown, type Book } from "@/api";
import {
  AlertDialog,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogCancel,
} from "@/components/ui/alert-dialog";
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
  FieldGroup,
  FieldLabel,
  FieldDescription,
  FieldError,
  FieldContent,
} from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import OptionSelect from "@/components/OptionSelect.vue";
import { SelectItem } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { Separator } from "@/components/ui/separator";
import { Textarea } from "@/components/ui/textarea";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { focusInvalid, scopeNames, scopeHelp, useSubmit } from "./team";
import Members from "./Members.vue";
import FormError from "@/components/FormError.vue";
import PermissionDialog from "@/ai/admin/PermissionDialog.vue";
const { current: space, user } = useSpaces();

const props = defineProps<{
  book?: Book;
  stale?: boolean;
  loading?: boolean;
}>();
const open = defineModel<boolean>("open", { required: true });
const emit = defineEmits<{ refresh: []; created: [id: string] }>();
const savingMember = ref(false);
const aiOpen = ref(false);
const transferError = ref("");
const uncertain = ref(false);
const {
  busy: savingSettings,
  submit,
  cancel,
} = useSubmit((reason) => {
  if (reason instanceof ApiError) {
    if (reason.status === 401) return;
    if (["user_not_found", "same_owner"].includes(reason.code)) {
      transferError.value = reason.message;
      focusInvalid("transfer-book");
      return;
    }
    if (writeResultUnknown(reason)) {
      uncertain.value = true;
      emit("refresh");
      return;
    }
    if ([403, 404, 409].includes(reason.status)) emit("refresh");
    // 版本冲突由刷新后的版本差异和「加载最新设置」入口处理。
    if (reason.code === "book_conflict") return;
  }
  toast.error(message(reason));
});
const busy = computed(() => savingSettings.value || savingMember.value);
const tab = ref("info");
const owner = computed(() => !props.book || props.book.role === "owner");
const manage = computed(() => owner.value || props.book?.role === "admin");
const info = reactive<
  Pick<Book, "name" | "description" | "visibility" | "review">
>({ name: "", description: "", visibility: "private", review: false });
const personal = reactive({
  group: "",
  pinned: false,
  starred: false,
  position: 0,
});
const newOwner = ref("");
const nameTouched = ref(false);
const invalidName = computed(
  () =>
    nameTouched.value &&
    (!info.name.trim() || /\p{Cc}/u.test(info.name.trim())),
);
const invalidGroup = computed(() => /\p{Cc}/u.test(personal.group.trim()));
const invalidPosition = computed(() => {
  const value = Number(personal.position);
  return (
    !String(personal.position).trim() ||
    !Number.isInteger(value) ||
    value < 0 ||
    value > 2147483647
  );
});
const baseVersion = ref(0);
// 仅允许用户主动丢弃旧输入，避免列表刷新覆盖表单或绕过版本校验。
const newerVersion = computed(
  () => !!props.book && props.book.version > baseVersion.value,
);
const blocked = computed(
  () =>
    busy.value ||
    props.loading ||
    props.stale ||
    newerVersion.value ||
    uncertain.value,
);
const pending = shallowRef<{
  title: string;
  detail: string;
  command: () => void;
} | null>(null);
function reset() {
  const b = props.book;
  tab.value = b?.archived
    ? "personal"
    : owner.value
      ? "info"
      : manage.value
        ? "members"
        : "personal";
  newOwner.value = transferError.value = "";
  uncertain.value = false;
  nameTouched.value = false;
  baseVersion.value = b?.version ?? 0;
  Object.assign(info, {
    name: b?.name ?? "",
    description: b?.description ?? "",
    visibility: space.value.personal ? "private" : (b?.visibility ?? "private"),
    review: space.value.personal ? false : (b?.review ?? false),
  });
  Object.assign(personal, {
    group: b?.group ?? "",
    pinned: b?.pinned ?? false,
    starred: b?.starred ?? false,
    position: b?.position ?? 0,
  });
}
watch(
  [
    open,
    () => props.book?.id,
    () => props.book?.role,
    () => props.book?.archived,
  ],
  () => {
    cancel();
    savingMember.value = false;
    aiOpen.value = false;
    pending.value = null;
    if (open.value) reset();
  },
  { immediate: true },
);
function memberChanged(previous?: number) {
  // 成员变更也会递增文集版本。仅接续本弹窗成功写入的版本，保留并发冲突检测。
  if (baseVersion.value === previous) baseVersion.value++;
  emit("refresh");
}

const successMessages: Record<BookChange["action"], string> = {
  update: "文集设置已保存",
  preference: "个人偏好已保存",
  transfer: "文集所有权已转让",
  archive: "文集已归档",
  unarchive: "已取消归档",
  delete: "文集已移入回收站",
  restore: "文集已恢复",
};

function change(input: BookChange) {
  if (blocked.value) return;
  const b = props.book;
  submit(async (signal) => {
    if (b) {
      await bookApi.change(b.id, baseVersion.value, input, signal);
      if (signal.aborted) return;
      toast.success(successMessages[input.action]);
      open.value = false;
      emit("refresh");
    } else if (input.action === "update") {
      const { id } = await bookApi.create(
        { ...info, name: input.name },
        signal,
      );
      if (signal.aborted) return;
      toast.success("文集已创建");
      open.value = false;
      emit("created", id);
    }
  });
}
function saveInfo() {
  if (blocked.value) return;
  nameTouched.value = true;
  if (invalidName.value) return focusInvalid("book-info");
  const save = () =>
    change({ action: "update", ...info, name: info.name.trim() });
  const b = props.book;
  if (!b || info.visibility === b.visibility) return save();
  const detail =
    info.visibility === "private"
      ? "已有成员授权会被清空，分享链接将被撤销。"
      : info.visibility === "members"
        ? "保存后只有受邀成员和所有者可以访问。"
        : "当前及日后加入的团队成员均可阅读已发布文档。";
  pending.value = {
    title: "更改可见范围？",
    detail: "「" + b.name + "」" + detail,
    command: save,
  };
}
function ask(action: "transfer" | "archive" | "delete") {
  if (blocked.value || !props.book) return;
  const b = props.book;
  const name = newOwner.value.trim();
  if (action === "transfer" && !name) {
    transferError.value = "请输入新所有者的团队账号。";
    return focusInvalid("transfer-book");
  }
  const details = {
    transfer: [
      "转让文集所有权？",
      "将「" +
        b.name +
        "」转让给 " +
        name +
        "。" +
        (b.visibility === "private"
          ? "此文集仅所有者可见，转让后你将无法访问。"
          : "对方将成为所有者，你的角色将变为管理员。"),
    ],
    archive: [
      "归档文集？",
      "「" + b.name + "」中的所有文档将变为只读，取消归档后可继续编辑。",
    ],
    delete: [
      "删除文集？",
      "「" +
        b.name +
        "」和全部文档会移入回收站，成员将无法访问。只有所有者可以恢复。",
    ],
  };
  pending.value = {
    title: details[action][0],
    detail: details[action][1],
    command: () =>
      change(action === "transfer" ? { action, name } : { action }),
  };
}
function confirm() {
  pending.value?.command();
  pending.value = null;
}
</script>
<template>
  <Dialog
    :open="open"
    @update:open="
      (value) => {
        if (!busy) open = value;
      }
    "
  >
    <DialogLayout :show-close-button="!busy" :size="book ? 'settings' : 'form'">
      <DialogHeader>
        <DialogTitle>{{ book ? "文集设置" : "新建文集" }}</DialogTitle>
        <DialogDescription class="truncate pr-4">{{
          label(space) + " · " + (book?.name ?? "负责人 " + user.name)
        }}</DialogDescription>
      </DialogHeader>
      <Tabs
        v-model="tab"
        class="min-h-0 min-w-0 flex-1 gap-4 [@media(max-height:540px)]:gap-2"
      >
        <TabsList
          aria-label="文集设置"
          v-if="book && manage"
          class="w-full shrink-0"
        >
          <TabsTrigger
            :disabled="busy"
            v-if="owner && !book.archived"
            value="info"
            >基本信息</TabsTrigger
          >
          <TabsTrigger
            :disabled="busy"
            v-if="manage && !space.personal"
            value="members"
            >成员</TabsTrigger
          >
          <TabsTrigger :disabled="busy" value="personal">个人偏好</TabsTrigger>
          <TabsTrigger :disabled="busy" v-if="owner" value="more"
            >更多</TabsTrigger
          >
        </TabsList>
        <Button
          v-if="stale"
          :disabled="loading"
          variant="outline"
          size="sm"
          @click="emit('refresh')"
          >重新加载文集列表</Button
        >
        <template v-else-if="newerVersion && tab !== 'members'">
          <FormError
            kind="conflict"
            message="文集已有更新，加载最新设置会舍弃当前输入。"
          />
          <Button variant="outline" size="sm" @click="reset"
            >加载最新设置</Button
          >
        </template>
        <template v-else-if="uncertain">
          <FormError
            kind="review"
            message="保存结果尚未确认，请核对文集列表后再操作。"
          />
          <Button
            variant="outline"
            size="sm"
            :disabled="loading"
            @click="
              open = false;
              emit('refresh');
            "
            >关闭并刷新列表</Button
          >
        </template>
        <TabsContent
          v-if="owner && !book?.archived"
          value="info"
          class="flex min-h-0 flex-col"
          ><DialogBody
            ><div class="grid gap-4 p-1">
              <form id="book-info" novalidate @submit.prevent="saveInfo">
                <FieldGroup class="gap-4">
                  <Field :data-invalid="invalidName"
                    ><FieldLabel for="book-name">文集名称</FieldLabel>
                    <Input
                      :disabled="busy"
                      id="book-name"
                      v-model="info.name"
                      :aria-invalid="invalidName"
                      :aria-describedby="
                        invalidName ? 'book-name-error' : undefined
                      "
                      @blur="nameTouched = true"
                      required
                      maxlength="120"
                      placeholder="例如，产品研发手册"
                    />
                    <FieldError v-if="invalidName" id="book-name-error"
                      >请填写文集名称，不能包含控制字符。</FieldError
                    >
                  </Field>
                  <Field
                    ><FieldLabel for="description">简介</FieldLabel>
                    <Textarea
                      :disabled="busy"
                      id="description"
                      v-model="info.description"
                      maxlength="1000"
                      placeholder="简要介绍文集内容（选填）"
                    />
                  </Field>
                  <FieldDescription v-if="space.personal"
                    >个人私有。发布后仍需主动分享才能对外阅读。</FieldDescription
                  >
                  <template v-else>
                    <FieldDescription v-if="!book"
                      >文集归属当前团队，离队前需交接给其他成员。</FieldDescription
                    >
                    <Field>
                      <FieldLabel for="scope">可见范围</FieldLabel>
                      <OptionSelect
                        :disabled="busy"
                        id="scope"
                        v-model="info.visibility"
                      >
                        <SelectItem
                          v-for="(label, value) in scopeNames"
                          :key="value"
                          :value="value"
                          >{{ label }}</SelectItem
                        >
                      </OptionSelect>
                      <FieldDescription>{{
                        scopeHelp[info.visibility]
                      }}</FieldDescription>
                    </Field>
                    <Field orientation="horizontal">
                      <FieldContent>
                        <FieldLabel for="review">发布前审核</FieldLabel>
                        <FieldDescription
                          >需文集管理员或所有者审核通过后发布。</FieldDescription
                        >
                      </FieldContent>
                      <Switch
                        :disabled="busy"
                        id="review"
                        v-model="info.review"
                      /> </Field
                  ></template>
                </FieldGroup>
              </form></div></DialogBody
        ></TabsContent>
        <TabsContent
          v-if="book && manage && !space.personal"
          value="members"
          class="flex min-h-0 flex-col"
        >
          <Members
            :key="
              [book.id, book.role, book.archived, book.visibility].join('/')
            "
            :book="book"
            :stale="stale || loading || uncertain"
            @busy="savingMember = $event"
            @refresh="memberChanged"
          />
        </TabsContent>
        <TabsContent v-if="book" value="personal" class="flex min-h-0 flex-col"
          ><DialogBody
            ><div class="grid gap-4 p-1">
              <form
                id="book-personal"
                novalidate
                @submit.prevent="
                  invalidGroup || invalidPosition
                    ? focusInvalid('book-personal')
                    : change({
                        action: 'preference',
                        ...personal,
                        group: personal.group.trim(),
                        position: Number(personal.position),
                      })
                "
              >
                <FieldGroup class="gap-4">
                  <FieldDescription>这些设置只对你生效。</FieldDescription>
                  <Field :data-invalid="invalidGroup"
                    ><FieldLabel for="group">个人分组</FieldLabel>
                    <Input
                      :disabled="busy"
                      id="group"
                      v-model="personal.group"
                      :aria-invalid="invalidGroup"
                      :aria-describedby="
                        invalidGroup ? 'group-error' : undefined
                      "
                      maxlength="64"
                      placeholder="输入分组名，留空则取消分组"
                    />
                    <FieldError v-if="invalidGroup" id="group-error"
                      >分组名不能包含控制字符。</FieldError
                    >
                  </Field>
                  <Field :data-invalid="invalidPosition"
                    ><FieldLabel for="position">排序</FieldLabel>
                    <Input
                      :disabled="busy"
                      id="position"
                      :aria-invalid="invalidPosition"
                      :aria-describedby="
                        invalidPosition ? 'position-error' : 'position-help'
                      "
                      v-model="personal.position"
                      type="number"
                      min="0"
                      max="2147483647"
                      step="1"
                      required
                    />
                    <FieldError v-if="invalidPosition" id="position-error"
                      >请输入 0 至 2147483647 之间的整数。</FieldError
                    >
                    <FieldDescription id="position-help"
                      >置顶优先，同一优先级下数字越小越靠前。</FieldDescription
                    >
                  </Field>
                  <Field orientation="horizontal"
                    ><FieldLabel for="pinned">置顶文集</FieldLabel
                    ><Switch
                      :disabled="busy"
                      id="pinned"
                      v-model="personal.pinned"
                  /></Field>
                  <Field orientation="horizontal"
                    ><FieldLabel for="starred">收藏文集</FieldLabel
                    ><Switch
                      :disabled="busy"
                      id="starred"
                      v-model="personal.starred"
                  /></Field>
                </FieldGroup>
              </form></div></DialogBody
        ></TabsContent>
        <TabsContent
          v-if="book && owner"
          value="more"
          class="flex min-h-0 flex-col"
          ><DialogBody
            ><div class="grid gap-4 p-1">
              <template v-if="!book.archived">
                <Field orientation="horizontal">
                  <FieldContent>
                    <FieldLabel>AI 内容保护</FieldLabel>
                    <FieldDescription
                      >控制本集文档能否用于 AI 写作和引用。</FieldDescription
                    >
                  </FieldContent>
                  <Button
                    type="button"
                    variant="outline"
                    :disabled="blocked"
                    @click="aiOpen = true"
                    >管理权限</Button
                  >
                </Field>
                <Separator />
              </template>
              <Field orientation="horizontal">
                <FieldContent>
                  <FieldLabel>归档管理</FieldLabel>
                  <FieldDescription>{{
                    book.archived
                      ? "恢复后将允许编辑。"
                      : "归档后文档将变为只读。"
                  }}</FieldDescription>
                </FieldContent>
                <Button
                  v-if="book.archived"
                  variant="outline"
                  :disabled="blocked"
                  @click="change({ action: 'unarchive' })"
                  ><ArchiveRestore />取消归档</Button
                >
                <Button
                  v-else
                  variant="outline"
                  :disabled="blocked"
                  @click="ask('archive')"
                  ><Archive />归档文集</Button
                >
              </Field>
              <template v-if="!book.archived && !space.personal">
                <Separator />
                <form
                  id="transfer-book"
                  novalidate
                  @submit.prevent="ask('transfer')"
                >
                  <Field :data-invalid="!!transferError">
                    <FieldLabel for="new-owner">转让所有权</FieldLabel>
                    <div class="flex gap-2">
                      <Input
                        :disabled="busy"
                        id="new-owner"
                        v-model="newOwner"
                        :aria-invalid="!!transferError"
                        :aria-describedby="
                          transferError ? 'new-owner-error' : undefined
                        "
                        @input="transferError = ''"
                        maxlength="64"
                        placeholder="新所有者的团队账号"
                      />
                      <Button
                        variant="outline"
                        :disabled="blocked"
                        type="submit"
                        ><UserRoundCheck />转让</Button
                      >
                    </div>
                    <FieldError v-if="transferError" id="new-owner-error">{{
                      transferError
                    }}</FieldError>
                  </Field>
                </form>
              </template>
              <Separator />
              <Field orientation="horizontal">
                <FieldContent
                  ><FieldLabel>删除文集</FieldLabel>
                  <FieldDescription>将全部内容移入回收站。</FieldDescription>
                </FieldContent>
                <Button
                  variant="destructive"
                  :disabled="blocked"
                  @click="ask('delete')"
                  ><Trash2 />删除文集</Button
                >
              </Field>
            </div></DialogBody
          ></TabsContent
        >
      </Tabs>
      <DialogFooter v-if="tab === 'info' || tab === 'personal'">
        <Button variant="outline" :disabled="busy" @click="open = false"
          >取消</Button
        >
        <Button
          type="submit"
          :form="tab === 'info' ? 'book-info' : 'book-personal'"
          :disabled="blocked"
          ><ActionLabel
            :busy="busy"
            busy-label="保存中…"
            :label="book ? '保存设置' : '创建文集'"
        /></Button>
      </DialogFooter>
    </DialogLayout>
    <PermissionDialog
      v-model:open="aiOpen"
      :target="
        book ? { kind: 'book', id: book.id, name: book.name } : undefined
      "
      :disabled="blocked || !owner || book?.archived"
      @refresh="emit('refresh')"
    />
    <AlertDialog
      :open="!!pending"
      @update:open="
        (value) => {
          if (!value) pending = null;
        }
      "
    >
      <DialogLayout confirmation>
        <AlertDialogHeader>
          <AlertDialogTitle class="wrap-anywhere">{{
            pending?.title
          }}</AlertDialogTitle>
        </AlertDialogHeader>
        <DialogBody
          ><AlertDialogDescription class="wrap-anywhere">{{
            pending?.detail
          }}</AlertDialogDescription></DialogBody
        >
        <AlertDialogFooter
          ><AlertDialogCancel>取消</AlertDialogCancel
          ><Button :disabled="blocked" @click="confirm"
            >确认</Button
          ></AlertDialogFooter
        >
      </DialogLayout>
    </AlertDialog>
  </Dialog>
</template>
