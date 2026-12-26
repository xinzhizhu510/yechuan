<script setup lang="ts">
import ActionLabel from "@/components/ActionLabel.vue";
import {
  computed,
  ref,
  shallowRef,
  reactive,
  onMounted,
  onScopeDispose,
  nextTick,
} from "vue";
import AdminFormLayout from "@/components/AdminFormLayout.vue";
import {
  Field,
  FieldLabel,
  FieldContent,
  FieldDescription,
  FieldError,
} from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { Separator } from "@/components/ui/separator";
import { Skeleton } from "@/components/ui/skeleton";
import { Button } from "@/components/ui/button";
import CredentialInput from "@/components/CredentialInput.vue";
import FormError from "@/components/FormError.vue";
import LoadError from "@/components/LoadError.vue";
import ActionDialog from "./ActionDialog.vue";
import { focusInvalid, useSubmit } from "@/team/team";
import { toast } from "@/lib/feedback";
import { ApiError, message, transientFailure, writeResultUnknown } from "@/api";
import { spacesApi, size, roleNames, type Stats } from "./api";
import { useSpaces, go } from "./context";
import { label } from "./model";

const props = defineProps<{ create: boolean }>();
const { current: space, directory, switchTo, refresh } = useSpaces();
const personal = computed(() => !props.create && space.value.personal);
const owner = computed(() => props.create || space.value.role === "owner");
const editable = computed(() => props.create || space.value.role !== "member");
const summary = shallowRef<Stats>(),
  loadError = ref(""),
  summaryStale = ref(false),
  loading = ref(false);
const metrics = computed(() => {
  const stats = summary.value;
  if (!stats) return [];
  return [
    {
      label: "文集",
      value: stats.books + " 本",
      detail: personal.value
        ? "仅本人管理"
        : stats.members + " 位成员 · " + stats.pendingBooks + " 本待接管",
    },
    {
      label: "已用空间",
      value: size(stats.bytes),
      detail: stats.quota ? "额度 " + size(stats.quota) : "未设置额度",
    },
    {
      label: "分享",
      value: stats.shares + " 条",
      detail: space.value.allowShare ? "可创建外部分享" : "对外分享已关闭",
    },
  ];
});
const form = reactive({
  name: "",
  icon: "",
  description: "",
  defaultCreate: false,
  allowCodes: true,
  allowShare: false,
  allowExport: true,
});
const version = ref(0);
const invalidName = computed(
  () =>
    !personal.value &&
    (Array.from(form.name.trim()).length < 2 || /\p{Cc}/u.test(form.name)),
);
const conflict = ref("");
const refreshFailed = ref(false);
const changed = computed(
  () =>
    !!conflict.value ||
    refreshFailed.value ||
    (!personal.value && !props.create && version.value !== space.value.version),
);
const touched = ref(false);
const passwordError = ref(""),
  confirmError = ref("");
const { submit, busy } = useSubmit((e) => {
  if (e instanceof ApiError && e.code === "invalid_current_password") {
    passwordError.value = e.message;
    void nextTick(() => document.getElementById("confirm-password")?.focus());
    return;
  }
  if (e instanceof ApiError && e.code === "name_mismatch") {
    confirmError.value = e.message;
    void nextTick(() => document.getElementById("confirm-team")?.focus());
    return;
  }
  if (!props.create && action.value === "save" && e instanceof ApiError) {
    if (e.code === "space_conflict") conflict.value = e.message;
    else if (writeResultUnknown(e))
      conflict.value = "保存结果待确认，请加载最新设置后核对。";
    if (conflict.value) {
      open.value = false;
      return;
    }
  }
  toast.error(message(e));
});
function reset() {
  const s = space.value;
  version.value = s.version;
  if (!props.create)
    Object.assign(form, {
      name: s.name,
      icon: s.icon,
      description: s.description,
      defaultCreate: s.defaultCreate,
      allowCodes: s.allowCodes,
      allowShare: s.externalEnabled,
      allowExport: s.allowExport,
    });
  touched.value = false;
  conflict.value = "";
  refreshFailed.value = false;
}
reset();
let request: AbortController | undefined;
async function load() {
  if (props.create || !editable.value) return;
  request?.abort();
  const { signal } = (request = new AbortController());
  loading.value = true;
  try {
    const data = await spacesApi.summary(space.value.id, signal);
    if (!signal.aborted) {
      summary.value = data;
      loadError.value = "";
      summaryStale.value = false;
    }
  } catch (e) {
    if (signal.aborted) return;
    if (summary.value && transientFailure(e)) {
      if (!summaryStale.value) toast.error("空间概览刷新失败，请重新加载。");
      summaryStale.value = true;
    } else {
      loadError.value = message(e);
      summary.value = undefined;
      summaryStale.value = false;
    }
  } finally {
    if (!signal.aborted) loading.value = false;
  }
}
onMounted(load);
onScopeDispose(() => request?.abort());
const action = ref<"leave" | "dissolve" | "save">("save");
const confirmName = ref(""),
  password = ref(""),
  open = ref(false);
const titles = { leave: "退出团队", dissolve: "解散团队", save: "保存设置" };
const instructions = computed(() => {
  const target = "「" + label(space.value) + "」";
  if (action.value === "leave")
    return (
      "退出" +
      target +
      "后将失去该团队的全部访问权限。请先在资产页完成文集交接。"
    );
  if (action.value === "dissolve")
    return (
      target +
      "共有 " +
      summary.value?.members +
      " 位成员、" +
      summary.value?.books +
      " 本文集、" +
      summary.value?.pendingBooks +
      " 本待接管文集和 " +
      summary.value?.shares +
      " 条分享。解散会立即停止访问、邀请与分享。30 天内可向平台申请恢复。"
    );
  return (
    "请确认对" +
    target +
    "的修改。" +
    (!form.allowShare && space.value.externalEnabled
      ? "关闭对外分享将撤销现有外链，重新开启也不会恢复。"
      : "") +
    (!form.allowCodes && space.value.allowCodes
      ? "关闭邀请码会停止已有的非定向邀请。"
      : "")
  );
});
function ask(type: typeof action.value) {
  action.value = type;
  confirmName.value =
    password.value =
    confirmError.value =
    passwordError.value =
      "";
  open.value = true;
}
// 保存已成功但重新读取中断时，重试按钮只读最新设置，不再提交保存。
async function reloadSettings(signal: AbortSignal) {
  try {
    if (!(await refresh()) || signal.aborted) return;
    reset();
    await load();
  } catch (e) {
    if (signal.aborted) return;
    if (!refreshFailed.value) toast.error(message(e));
    refreshFailed.value = true;
  }
}
function save() {
  touched.value = true;
  if (invalidName.value) return focusInvalid("space-settings");
  if (changed.value || busy.value || !editable.value) return;
  if (
    !props.create &&
    ((!form.allowShare && space.value.externalEnabled) ||
      (!form.allowCodes && space.value.allowCodes))
  )
    return ask("save");
  action.value = "save";
  commit();
}
function commit() {
  const type = action.value;
  void submit(async (signal) => {
    if (type === "leave" || type === "dissolve") {
      await spacesApi.update(
        space.value.id,
        type === "leave" ? "leave" : "lifecycle",
        type === "leave"
          ? {}
          : { action: type, name: confirmName.value, password: password.value },
        signal,
      );
      if (signal.aborted) return;
      password.value = "";
      open.value = false;
      toast.success(type === "leave" ? "已退出团队" : "团队已解散");
      await switchTo(
        directory.value.items.find((s) => s.personal)!.id,
        "#teams",
      );
      return;
    }
    if (props.create) {
      const { id } = await spacesApi.create(
        { ...form, name: form.name.trim() },
        signal,
      );
      if (signal.aborted) return;
      toast.success("团队已创建");
      await switchTo(id, "");
      return;
    }
    const { allowShare, allowExport, ...details } = form;
    const data = personal.value
      ? { allowShare }
      : {
          ...details,
          version: version.value,
          ...(owner.value
            ? {
                allowExport,
                ...(allowShare !== space.value.externalEnabled
                  ? { allowShare }
                  : {}),
              }
            : {}),
        };
    await spacesApi.update(space.value.id, "settings", data, signal);
    if (signal.aborted) return;
    open.value = false;
    toast.success("设置已保存");
    await reloadSettings(signal);
  });
}
</script>
<template>
  <AdminFormLayout
    :form-id="editable ? 'space-settings' : undefined"
    :label="create ? '创建团队' : personal ? '个人空间设置' : '团队设置'"
    @submit="save"
  >
    <template v-if="!create && editable" #overview>
      <LoadError
        v-if="loadError"
        :error="loadError"
        :loading="loading"
        @retry="load"
      />
      <dl
        v-else-if="summary"
        :aria-label="personal ? '个人空间概览' : '团队空间概览'"
        class="grid gap-4 @sm/form:grid-cols-3"
      >
        <div
          v-for="item in metrics"
          :key="item.label"
          class="grid min-w-0 grid-cols-[5rem_minmax(0,1fr)] items-baseline gap-1 wrap-anywhere @sm/form:grid-cols-1"
        >
          <dt class="text-sm text-muted-foreground">{{ item.label }}</dt>
          <dd class="text-lg font-semibold tabular-nums">{{ item.value }}</dd>
          <dd
            class="col-start-2 text-sm text-muted-foreground @sm/form:col-start-auto"
          >
            {{ item.detail }}
          </dd>
        </div>
      </dl>

      <div
        v-else-if="loading"
        role="status"
        class="grid gap-4 @sm/form:grid-cols-3"
      >
        <span class="sr-only">正在加载空间概览</span>
        <Skeleton v-for="i in 3" :key="i" class="h-14 @sm/form:h-19" />
      </div>
      <Button
        v-if="summaryStale"
        type="button"
        variant="outline"
        :disabled="loading || busy"
        class="justify-self-start"
        @click="load"
        >重新加载空间概览</Button
      >
      <Separator />
    </template>
    <template v-if="editable">
      <template v-if="!personal">
        <div
          class="grid grid-cols-1 gap-3 @sm/form:grid-cols-[minmax(0,1fr)_6rem]"
        >
          <Field :data-invalid="touched && invalidName"
            ><FieldLabel for="team-name">团队名称</FieldLabel
            ><Input
              id="team-name"
              v-model="form.name"
              maxlength="40"
              required
              :disabled="busy"
              placeholder="例如，产品研发部"
              :aria-invalid="touched && invalidName"
              :aria-describedby="
                touched && invalidName
                  ? 'name-error'
                  : create
                    ? undefined
                    : 'team-code'
              "
            />
            <FieldDescription
              v-if="!create"
              id="team-code"
              class="wrap-anywhere"
              >团队编号
              {{ space.code }}。更改名称不会影响已有链接。</FieldDescription
            >
            <FieldError v-if="touched && invalidName" id="name-error"
              >名称需为 2～40 个字符，不能包含控制字符。</FieldError
            ></Field
          >
          <Field
            ><FieldLabel for="team-icon">图标</FieldLabel
            ><Input
              id="team-icon"
              v-model="form.icon"
              maxlength="4"
              :disabled="busy"
              placeholder="可选"
          /></Field>
        </div>
        <Field
          ><FieldLabel for="team-summary">团队简介</FieldLabel
          ><Textarea
            id="team-summary"
            v-model="form.description"
            :disabled="busy"
            maxlength="200"
            :aria-describedby="create ? 'team-create-description' : undefined"
            placeholder="简要介绍团队的用途（选填）"
          />
          <FieldDescription v-if="create" id="team-create-description"
            >创建后你将成为团队所有者，个人文集不会自动复制到团队。</FieldDescription
          >
        </Field>
        <Separator />
        <Field orientation="horizontal"
          ><FieldContent
            ><FieldLabel for="invite-codes">允许邀请码和邀请链接</FieldLabel
            ><FieldDescription
              >关闭后只能按完整账号定向邀请。</FieldDescription
            ></FieldContent
          ><Switch id="invite-codes" v-model="form.allowCodes" :disabled="busy"
        /></Field>
        <Field orientation="horizontal"
          ><FieldContent
            ><FieldLabel for="new-member-create">新成员可创建文集</FieldLabel
            ><FieldDescription
              >只影响之后加入的成员。已有成员请在团队成员页单独授权。</FieldDescription
            ></FieldContent
          ><Switch
            id="new-member-create"
            v-model="form.defaultCreate"
            :disabled="busy"
        /></Field>
        <Field v-if="owner" orientation="horizontal"
          ><FieldContent
            ><FieldLabel for="allow-export">允许导出</FieldLabel
            ><FieldDescription
              >允许有阅读权限的成员导出文档。</FieldDescription
            ></FieldContent
          ><Switch
            id="allow-export"
            v-model="form.allowExport"
            :disabled="busy"
        /></Field>
      </template>
      <Field v-if="owner" orientation="horizontal"
        ><FieldContent
          ><FieldLabel for="allow-share">对外分享</FieldLabel
          ><FieldDescription id="allow-share-description">{{
            !directory.allowExternal
              ? "平台已禁止对外分享。"
              : personal
                ? "开启后仍需手动创建公开或密码链接。关闭后已有外链将失效。"
                : "允许创建公开或密码链接。关闭后已有外链将失效。"
          }}</FieldDescription></FieldContent
        ><Switch
          id="allow-share"
          aria-describedby="allow-share-description"
          v-model="form.allowShare"
          :disabled="
            busy ||
            (!directory.allowExternal && (create || !space.externalEnabled))
          "
      /></Field>
      <FormError
        kind="review"
        v-if="conflict || (changed && !refreshFailed)"
        :message="conflict || '其他管理员已更新设置，请重新加载后再编辑。'"
      />
    </template>
    <section v-else class="grid min-w-0 gap-2 text-sm wrap-anywhere">
      <h2 class="text-base font-medium">{{ space.name }}</h2>
      <FieldDescription>{{
        space.description || "暂无团队简介"
      }}</FieldDescription>

      <p>
        {{ roleNames[space.role] }} ·
        {{ space.canCreate ? "可创建文集" : "需管理员授权后创建文集" }}
      </p>
      <p>
        {{ space.allowShare ? "允许对外分享" : "对外分享已关闭" }} ·
        {{ space.allowExport ? "允许导出" : "导出已关闭" }}
      </p>
    </section>
    <template v-if="editable" #actions>
      <Button
        type="submit"
        :disabled="
          busy ||
          changed ||
          (personal && !directory.allowExternal && !space.externalEnabled)
        "
        ><ActionLabel
          :busy="busy"
          busy-label="保存中…"
          :label="create ? '创建团队' : '保存设置'"
      /></Button>
      <Button
        variant="outline"
        :disabled="busy"
        type="button"
        @click="
          create ? go('#teams') : changed ? submit(reloadSettings) : reset()
        "
        >{{ create ? "取消" : changed ? "加载最新设置" : "重置" }}</Button
      >
    </template>
    <template v-if="!create && !personal" #after>
      <Separator />
      <section class="grid min-w-0 gap-4">
        <div class="grid gap-1.5">
          <h2 class="text-base font-medium">所有权与退出</h2>
          <FieldDescription
            >团队内容留在团队。退出前先在资产页将文集交接给其他成员。</FieldDescription
          >
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <Button variant="outline" @click="go('#space/assets')"
            >交接文集</Button
          >
          <Button v-if="owner" variant="outline" @click="go('#space/members')"
            >转让团队所有权</Button
          >
          <Button
            variant="destructive"
            :disabled="busy || (owner && (!summary || summaryStale || loading))"
            @click="ask(owner ? 'dissolve' : 'leave')"
            >{{ owner ? "解散团队" : "退出团队" }}</Button
          >
        </div>
      </section>
    </template>
  </AdminFormLayout>
  <ActionDialog
    v-model:open="open"
    :size="action === 'dissolve' ? 'form' : 'auto'"
    :title="titles[action]"
    :description="instructions"
    :confirm="titles[action]"
    danger
    :busy="busy"
    :blocked="
      action === 'dissolve' && (confirmName !== space.name || !password)
    "
    @submit="commit"
  >
    <template v-if="action === 'dissolve'">
      <Field :data-invalid="!!confirmError"
        ><FieldLabel for="confirm-team">输入团队名称以确认</FieldLabel
        ><Input
          id="confirm-team"
          v-model="confirmName"
          :disabled="busy"
          autocomplete="off"
          :aria-invalid="!!confirmError"
          :aria-describedby="confirmError ? 'confirm-team-error' : undefined"
          @input="confirmError = ''"
        /><FieldError v-if="confirmError" id="confirm-team-error">{{
          confirmError
        }}</FieldError></Field
      >
      <Field :data-invalid="!!passwordError"
        ><FieldLabel for="confirm-password">当前账号密码</FieldLabel
        ><CredentialInput
          kind="password"
          id="confirm-password"
          v-model="password"
          :disabled="busy"
          autocomplete="current-password"
          :aria-invalid="!!passwordError"
          :aria-describedby="
            passwordError ? 'confirm-password-error' : undefined
          "
          @input="passwordError = ''"
        /><FieldError v-if="passwordError" id="confirm-password-error">{{
          passwordError
        }}</FieldError></Field
      >
    </template>
  </ActionDialog>
</template>
