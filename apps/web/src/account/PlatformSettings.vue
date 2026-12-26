<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from "vue";
import {
  ApiError,
  message,
  transientFailure,
  writeResultUnknown,
  type User,
} from "@/api";
import { identityApi, type Policy } from "./api";
import { toast } from "@/lib/feedback";
import { useSubmit } from "@/team/team";
import { Button } from "@/components/ui/button";
import {
  Field,
  FieldDescription,
  FieldLabel,
  FieldContent,
} from "@/components/ui/field";
import { Switch } from "@/components/ui/switch";
import { Separator } from "@/components/ui/separator";
import {
  AlertDialog,
  AlertDialogTitle,
  AlertDialogDescription,
  AlertDialogCancel,
  AlertDialogHeader,
  AlertDialogFooter,
} from "@/components/ui/alert-dialog";
import DialogLayout from "@/components/DialogLayout.vue";
import AdminFormLayout from "@/components/AdminFormLayout.vue";
import DialogBody from "@/components/DialogBody.vue";
import LoadError from "@/components/LoadError.vue";
import PageSkeleton from "@/components/PageSkeleton.vue";
import FormError from "@/components/FormError.vue";
import RegistrationSelect from "./RegistrationSelect.vue";

defineProps<{ user: User }>();
const emit = defineEmits<{ changed: [] }>();
const saved = shallowRef<Policy>();
const form = ref<Policy>();
const confirm = ref(false);
const loadError = ref("");
const conflict = ref("");
const refreshFailed = ref(false);
const stale = computed(() => refreshFailed.value || !!conflict.value);
let reading = false;
const { busy, submit } = useSubmit((e) => {
  confirm.value = false;
  if (
    !form.value ||
    (e instanceof ApiError && [401, 403].includes(e.status)) ||
    (reading && !transientFailure(e))
  ) {
    saved.value = undefined;
    form.value = undefined;
    loadError.value = message(e);
    return;
  }
  if (reading) {
    if (!refreshFailed.value) toast.error(message(e));
    refreshFailed.value = true;
    return;
  }
  // 保存中断或版本冲突时要先读取服务端策略，不允许重放关闭外链等写操作。
  if (e instanceof ApiError && e.status === 409) conflict.value = e.message;
  else if (writeResultUnknown(e))
    conflict.value = "保存结果待确认，请重新加载并核对平台策略。";
  else toast.error(message(e));
});
function load() {
  submit(async (signal) => {
    reading = true;
    const policy = await identityApi.readPolicy(signal);
    if (signal.aborted) return;
    saved.value = policy;
    form.value = { ...policy };
    loadError.value = conflict.value = "";
    refreshFailed.value = false;
  });
}
function save() {
  if (!form.value || stale.value) return;
  if (
    !confirm.value &&
    !form.value.allowExternal &&
    saved.value?.allowExternal
  ) {
    confirm.value = true;
    return;
  }
  const input = { ...form.value };
  submit(async (signal) => {
    reading = false;
    const policy = await identityApi.savePolicy(input, signal);
    if (signal.aborted) return;
    confirm.value = false;
    saved.value = policy;
    form.value = { ...policy };
    toast.success("平台策略已保存");
    emit("changed");
  });
}
onMounted(load);
</script>
<template>
  <AdminFormLayout
    v-if="user.admin"
    label="注册与平台设置"
    :form-id="form ? 'platform-settings' : undefined"
    @submit="save"
  >
    <PageSkeleton
      v-if="!form && busy"
      label="正在加载平台策略"
      class="max-w-none p-0"
    />
    <LoadError v-else-if="!form" :error="loadError" @retry="load" />
    <template v-else>
      <RegistrationSelect
        v-model="form.registration"
        :disabled="busy || stale"
      />
      <FieldDescription
        >只影响新账号的创建。已有账号仍可登录并接受团队邀请。</FieldDescription
      >
      <Separator />
      <Field orientation="horizontal">
        <FieldContent>
          <FieldLabel for="allow-teams">允许普通账号创建团队</FieldLabel>
          <FieldDescription
            >关闭后，只有平台管理员可以创建团队。已有团队和成员权限保持不变。</FieldDescription
          >
        </FieldContent>
        <Switch
          id="allow-teams"
          v-model="form.allowTeams"
          :disabled="busy || stale"
        />
      </Field>
      <Field orientation="horizontal">
        <FieldContent>
          <FieldLabel for="new-team-permission"
            >为新注册账号授予创建团队权限</FieldLabel
          >
          <FieldDescription
            >关闭后需在「平台账号」中逐个授权。已有账号的创建资格保持不变。</FieldDescription
          >
        </FieldContent>
        <Switch
          id="new-team-permission"
          v-model="form.defaultCanCreate"
          :disabled="!form.allowTeams || busy || stale"
        />
      </Field>
      <Separator />
      <Field orientation="horizontal">
        <FieldContent>
          <FieldLabel for="external-share">允许空间开启对外分享</FieldLabel>
          <FieldDescription
            >关闭后将撤销全站所有公开和密码链接，指定成员分享不受影响。</FieldDescription
          >
        </FieldContent>
        <Switch
          id="external-share"
          v-model="form.allowExternal"
          :disabled="busy || stale"
        />
      </Field>
      <FormError kind="review" v-if="conflict" :message="conflict" />
    </template>
    <template #actions>
      <Button type="submit" :disabled="busy || stale">保存设置</Button>
      <Button type="button" variant="outline" :disabled="busy" @click="load"
        >重新加载</Button
      >
    </template>
  </AdminFormLayout>
  <AlertDialog :open="confirm" @update:open="!busy && (confirm = $event)">
    <DialogLayout confirmation>
      <AlertDialogHeader
        ><AlertDialogTitle
          >关闭全站对外分享？</AlertDialogTitle
        ></AlertDialogHeader
      >
      <DialogBody>
        <AlertDialogDescription
          >上次加载时有
          {{ saved?.externalShares }}
          条未撤销的外部链接。保存将立即撤销所有此类链接，包括刚创建的链接。重新开启后需另建链接。</AlertDialogDescription
        >
      </DialogBody>
      <AlertDialogFooter>
        <AlertDialogCancel :disabled="busy">取消</AlertDialogCancel>
        <Button
          type="button"
          variant="destructive"
          :disabled="busy"
          @click="save"
          >关闭并撤销链接</Button
        >
      </AlertDialogFooter>
    </DialogLayout>
  </AlertDialog>
</template>
