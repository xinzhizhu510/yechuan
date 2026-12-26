<script setup lang="ts">
import ActionLabel from "@/components/ActionLabel.vue";
import { vMotion } from "@/lib/motion";
import DateTimeField from "@/components/DateTimeField.vue";
import DialogBody from "@/components/DialogBody.vue";
import DialogLayout from "@/components/DialogLayout.vue";
import { computed, nextTick, ref, watch } from "vue";
import { Globe, LockKeyhole, Users } from "@lucide/vue";
import type { Book } from "@/api";
import {
  AlertDialog,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogCancel,
} from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";
import { DialogFooter } from "@/components/ui/dialog";
import {
  Field,
  FieldLabel,
  FieldDescription,
  FieldError,
} from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Separator } from "@/components/ui/separator";
import { Checkbox } from "@/components/ui/checkbox";
import FormError from "@/components/FormError.vue";
import AdminMembers from "./AdminMembers.vue";
import {
  type Access,
  type ShareTarget,
  type ShareInput,
  accessNames,
} from "./adminApi";
import { useSpaces } from "@/spaces/context";

const props = defineProps<{
  book: Book;
  doc?: ShareTarget;
  busy: boolean;
  stale?: boolean;
  conflict: string;
}>();
const emit = defineEmits<{
  submit: [data: ShareInput & { password: string }];
  cancel: [];
}>();
const form = ref<HTMLFormElement>();
const { current: space } = useSpaces();
const mode = ref<Access>(space.value.allowShare ? "password" : "members");
const options = computed(() =>
  (Object.keys(accessNames) as Access[]).filter((item) =>
    item === "members"
      ? !space.value.personal && props.book.visibility !== "private"
      : space.value.allowShare,
  ),
);
const password = ref("");
const memberNames = ref<string[]>([]);
const membersUnavailable = ref(true);
const blocked = computed(
  () =>
    props.busy ||
    props.stale ||
    !!props.conflict ||
    !options.value.includes(mode.value) ||
    (mode.value === "members" && membersUnavailable.value),
);
const fixed = ref(true),
  unlimited = ref(false);
const allowCopy = ref(false),
  allowDownload = ref(false),
  allowExport = ref(false);
const maxVisits = ref<number | string>("");
const expire = new Date();
expire.setDate(expire.getDate() + 7);
const until = ref(
  new Date(expire.getTime() - expire.getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 16),
);
const question = ref(false);
const publicPermissions = computed(() =>
  [
    "阅读",
    allowCopy.value && "复制正文",
    allowDownload.value && "下载附件",
    allowExport.value && "导出 Markdown",
  ]
    .filter(Boolean)
    .join("、"),
);
watch(
  () => props.book.visibility,
  () => {
    // 从全员可读切回指定成员后，不能沿用按账号添加的旧范围。
    memberNames.value = [];
  },
);
watch(blocked, (value) => {
  if (value) question.value = false;
});
const touched = ref(false);
const icons = { public: Globe, members: Users, password: LockKeyhole };
const badPassword = computed(() => {
  const size = new TextEncoder().encode(password.value).byteLength;
  return (
    mode.value === "password" &&
    (!password.value.trim() || size < 6 || size > 72)
  );
});
const badVisits = computed(
  () =>
    maxVisits.value !== "" &&
    (!Number.isInteger(Number(maxVisits.value)) ||
      Number(maxVisits.value) < 1 ||
      Number(maxVisits.value) > 2147483647),
);
const badDate = ref(false);
watch(until, () => (badDate.value = false));
watch(mode, () => {
  touched.value = false;
  password.value = "";
});
function submit(confirmed = false) {
  if (blocked.value || props.book.archived) return;
  touched.value = true;
  const at = new Date(until.value);
  badDate.value = !unlimited.value && !(at.getTime() > Date.now());
  if (
    badPassword.value ||
    badVisits.value ||
    badDate.value ||
    (mode.value === "members" && !memberNames.value.length)
  ) {
    question.value = false;
    // 提交按钮固定在表单下方，校验失败时把滚动区域内的首个错误带到视口。
    void nextTick(() =>
      form.value?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus(),
    );
    return;
  }
  if (!confirmed && mode.value === "public") {
    question.value = true;
    return;
  }
  question.value = false;
  emit("submit", {
    nodeId: props.doc?.id ?? "",
    expectedPublished: props.doc?.published,
    mode: mode.value,
    fixed: fixed.value,
    password: mode.value === "password" ? password.value : "",
    memberNames: mode.value === "members" ? memberNames.value : [],
    allowCopy: allowCopy.value,
    allowDownload: allowDownload.value,
    allowExport: allowExport.value,
    maxVisits: Number(maxVisits.value),
    expiresAt: unlimited.value ? null : at.toISOString(),
  });
}
</script>
<template>
  <form
    ref="form"
    class="flex min-h-0 min-w-0 flex-1 flex-col gap-4 [@media(max-height:540px)]:gap-2"
    novalidate
    @submit.prevent="submit()"
  >
    <Tabs v-model="mode" class="shrink-0">
      <TabsList aria-label="访问方式" class="w-full">
        <TabsTrigger
          v-for="value in options"
          :key="value"
          :value="value"
          :disabled="busy"
          ><component :is="icons[value]" class="max-sm:hidden" />{{
            accessNames[value]
          }}</TabsTrigger
        >
      </TabsList>
    </Tabs>
    <DialogBody :key="mode" class="flex-1">
      <div v-motion:layout class="grid min-w-0 gap-5 p-1">
        <Field
          v-if="mode === 'password'"
          :data-invalid="touched && badPassword"
        >
          <FieldLabel for="share-password">访问密码</FieldLabel>
          <Input
            id="share-password"
            v-model="password"
            autocomplete="new-password"
            maxlength="72"
            type="password"
            placeholder="设置独立的访问密码"
            :disabled="busy"
            :aria-invalid="touched && badPassword"
            aria-describedby="share-password-note"
          />
          <FieldError v-if="touched && badPassword" id="share-password-note"
            >请输入 6 至 72 字节的非空密码。</FieldError
          >
          <FieldDescription v-else id="share-password-note"
            >密码长度为 6 至 72
            字节。请单独告知访客，创建后无法查看密码。</FieldDescription
          >
        </Field>
        <AdminMembers
          v-else-if="mode === 'members'"
          :book="book"
          v-model="memberNames"
          :busy="busy"
          :invalid="touched && !memberNames.length"
          @unavailable="membersUnavailable = $event"
        />
        <FieldDescription v-else
          >任何获得链接的人均可阅读分享内容，无需登录或输入密码。</FieldDescription
        >
        <Separator />
        <div class="grid gap-2">
          <Field orientation="horizontal">
            <FieldLabel for="share-fixed">固定当前发布版</FieldLabel>
            <Switch id="share-fixed" v-model="fixed" :disabled="busy" />
          </Field>
          <FieldDescription
            >{{
              fixed
                ? doc
                  ? "锁定创建链接时该文档的发布版。"
                  : "锁定创建链接时已发布的文档，后续新增文档不会加入。"
                : doc
                  ? "文档重新发布后，访客可看到新版本。"
                  : "跟随最新发布版，包含以后新发布的文档。"
            }}草稿和待审修改不对访客开放。</FieldDescription
          >
        </div>
        <div class="grid min-w-0 gap-4 sm:grid-cols-2">
          <Field class="min-w-0" :data-invalid="badDate && !unlimited">
            <div class="flex items-center justify-between gap-2">
              <FieldLabel for="share-expires">到期时间</FieldLabel>
              <Field orientation="horizontal" class="w-fit gap-2">
                <Checkbox
                  id="share-forever"
                  v-model="unlimited"
                  :disabled="busy"
                />
                <FieldLabel for="share-forever">长期有效</FieldLabel>
              </Field>
            </div>
            <DateTimeField
              id="share-expires"
              v-model="until"
              label="到期时间"
              with-time
              :disabled="busy || unlimited"
              :aria-invalid="badDate && !unlimited"
              :aria-describedby="
                badDate && !unlimited ? 'share-date-error' : undefined
              "
            />
            <FieldError v-if="badDate && !unlimited" id="share-date-error"
              >请选择晚于当前的时间。</FieldError
            >
          </Field>
          <Field class="min-w-0" :data-invalid="touched && badVisits">
            <FieldLabel for="share-max">访问次数上限</FieldLabel>
            <Input
              id="share-max"
              v-model="maxVisits"
              type="number"
              min="1"
              max="2147483647"
              step="1"
              inputmode="numeric"
              placeholder="留空不限次数"
              :disabled="busy"
              :aria-invalid="touched && badVisits"
              :aria-describedby="
                touched && badVisits ? 'share-max-error' : undefined
              "
            />
            <FieldError v-if="touched && badVisits" id="share-max-error"
              >请填写 1 到 2147483647 之间的整数，或留空。</FieldError
            >
          </Field>
        </div>
        <div class="grid gap-3">
          <div class="flex flex-wrap gap-4">
            <Field orientation="horizontal" class="w-fit gap-2"
              ><Checkbox
                id="share-copy"
                v-model="allowCopy"
                :disabled="busy"
              /><FieldLabel for="share-copy">允许复制</FieldLabel></Field
            >
            <Field orientation="horizontal" class="w-fit gap-2"
              ><Checkbox
                id="share-download"
                v-model="allowDownload"
                :disabled="busy"
              /><FieldLabel for="share-download">下载附件</FieldLabel></Field
            >
            <Field orientation="horizontal" class="w-fit gap-2"
              ><Checkbox
                id="share-export"
                :disabled="busy || !space.allowExport"
                v-model="allowExport"
              /><FieldLabel for="share-export">导出 Markdown</FieldLabel></Field
            >
          </div>
          <FieldDescription
            >复制限制仅影响阅读页操作，无法防止截屏或另行提取内容。</FieldDescription
          >
        </div>
      </div></DialogBody
    >
    <FormError kind="conflict" v-if="conflict" :message="conflict" />
    <DialogFooter>
      <Button
        type="button"
        variant="outline"
        :disabled="busy"
        @click="emit('cancel')"
        >返回分享管理</Button
      >
      <Button type="submit" class="min-w-24" :disabled="blocked"
        ><ActionLabel :busy="busy" busy-label="正在创建…" label="创建链接"
      /></Button>
    </DialogFooter>
    <AlertDialog v-model:open="question">
      <DialogLayout confirmation>
        <AlertDialogHeader>
          <AlertDialogTitle
            >确认公开分享{{ doc ? "这篇文档" : "整本文集" }}？</AlertDialogTitle
          >
        </AlertDialogHeader>
        <DialogBody
          ><AlertDialogDescription class="wrap-anywhere"
            >任何获得链接的人均可阅读{{ doc ? "文档" : "文集" }}「{{
              doc?.title ?? book.name
            }}」{{
              fixed ? "创建时的发布内容" : "的最新发布内容及后续更新"
            }}，无需团队账号。允许{{ publicPermissions }}。{{
              unlimited ? "长期有效" : "有效期至 " + until.replace("T", " ")
            }}，{{
              maxVisits === ""
                ? "不限访问次数"
                : "最多访问 " + maxVisits + " 次"
            }}。</AlertDialogDescription
          ></DialogBody
        >
        <AlertDialogFooter>
          <AlertDialogCancel>取消</AlertDialogCancel>
          <Button type="button" :disabled="blocked" @click="submit(true)"
            >确认公开分享</Button
          >
        </AlertDialogFooter>
      </DialogLayout>
    </AlertDialog>
  </form>
</template>
