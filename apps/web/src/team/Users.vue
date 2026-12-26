<script setup lang="ts">
import ActionLabel from "@/components/ActionLabel.vue";
import DialogBody from "@/components/DialogBody.vue";
import DialogLayout from "@/components/DialogLayout.vue";
import { ref, shallowRef, watch } from "vue";
import { toast } from "@/lib/feedback";
import { useForm } from "vee-validate";
import { UserRoundPlus } from "@lucide/vue";
import { accountApi } from "./api";
import { ApiError, message, transientFailure, type User } from "@/api";
import {
  Dialog,
  DialogTitle,
  DialogTrigger,
  DialogFooter,
  DialogHeader,
  DialogDescription,
} from "@/components/ui/dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Field, FieldLabel } from "@/components/ui/field";
import { Switch } from "@/components/ui/switch";
import { Separator } from "@/components/ui/separator";
import AccountTable from "@/components/AccountTable.vue";
import CredentialsFields from "@/components/CredentialsFields.vue";
import UserActions from "@/account/UserActions.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { focusInvalid, useSubmit } from "./team";
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";

defineProps<{ user: User }>();
const open = defineModel<boolean>("open", { required: true });
const canCreate = ref(false),
  adding = ref(false),
  revision = ref(0);
const { handleSubmit, resetForm, setFieldError } = useForm<{
  name: string;
  password: string;
}>({ initialValues: { name: "", password: "" } });
const unavailable = ref(true);
const revoking = shallowRef<User>();
const { busy, submit, cancel } = useSubmit((reason) => {
  if (reason instanceof ApiError) {
    if (reason.status === 401) return;
    if (reason.status === 403) open.value = false;
    if (
      adding.value &&
      ["invalid_name", "name_taken", "invalid_password"].includes(reason.code)
    ) {
      setFieldError(
        reason.code === "invalid_password" ? "password" : "name",
        reason.message,
      );
      focusInvalid("create-account");
      return;
    }
    // 写入结果不明确时只复查列表，不重放授权或创建。
    if (transientFailure(reason) || reason.status === 404) revision.value++;
  }
  toast.error(message(reason));
});
watch(open, (show) => {
  if (!show) {
    cancel();
    adding.value = false;
    revoking.value = undefined;
  }
});
watch(unavailable, (state) => {
  if (state) revoking.value = undefined;
});
function restoreFocus(event: Event) {
  if (open.value) return;
  const target =
    document.getElementById("users-entry") ??
    document.getElementById("hub-sidebar-toggle") ??
    document.getElementById("books-sidebar-toggle");
  if (target) {
    event.preventDefault();
    target.focus();
  }
}
function clearForm() {
  canCreate.value = false;
  resetForm();
}
const create = handleSubmit(
  (values) =>
    submit(async (signal) => {
      if (!open.value || !adding.value || unavailable.value) return;
      await accountApi.create(
        {
          name: values.name.trim(),
          password: values.password,
          canCreate: canCreate.value,
        },
        signal,
      );
      if (signal.aborted) return;
      adding.value = false;
      revision.value++;
      toast.success("账号已创建");
    }),
  () => focusInvalid("create-account"),
);
function grant(user: User, enabled: boolean) {
  if (user.admin || unavailable.value || !open.value || busy.value) return;
  if (!enabled && revoking.value?.id !== user.id) {
    revoking.value = user;
    return;
  }
  revoking.value = undefined;
  submit(async (signal) => {
    await accountApi.grant(user.id, enabled, signal);
    if (signal.aborted) return;
    revision.value++;
    toast.success("创建团队权限已更新");
  });
}
</script>
<template>
  <Dialog :open="open" @update:open="!busy && (open = $event)">
    <DialogLayout
      :show-close-button="!busy"
      class="h-[min(calc(100dvh-1rem),46rem)] sm:max-w-3xl"
      @close-auto-focus="restoreFocus"
    >
      <DialogHeader
        ><DialogTitle>平台账号</DialogTitle>
        <DialogDescription
          >每个账号都有个人空间。加入团队需要单独邀请，创建资格同时受平台设置约束。</DialogDescription
        ></DialogHeader
      >
      <Dialog :open="adding" @update:open="!busy && (adding = $event)">
        <DialogTrigger as-child>
          <Button
            variant="outline"
            class="self-start"
            :disabled="busy || unavailable"
            ><UserRoundPlus />新建账号</Button
          >
        </DialogTrigger>
        <DialogLayout
          size="form"
          :show-close-button="!busy"
          @close-auto-focus="clearForm"
        >
          <DialogHeader>
            <DialogTitle>新建账号</DialogTitle>
            <DialogDescription
              >请安全交付临时密码。对方首次登录时必须更换密码。</DialogDescription
            >
          </DialogHeader>
          <DialogBody class="flex-1">
            <form
              id="create-account"
              @submit.prevent="create"
              novalidate
              class="grid gap-4 p-1"
            >
              <CredentialsFields prefix="new" creating :disabled="busy" />
              <Field orientation="horizontal">
                <Switch
                  id="create-permission"
                  v-model="canCreate"
                  :disabled="busy"
                />
                <FieldLabel for="create-permission">允许创建团队</FieldLabel>
              </Field>
            </form>
          </DialogBody>
          <DialogFooter>
            <Button variant="outline" :disabled="busy" @click="adding = false"
              >取消</Button
            >
            <Button
              type="submit"
              form="create-account"
              :disabled="busy || unavailable"
              ><ActionLabel
                :busy="busy"
                busy-label="正在创建…"
                label="创建账号"
            /></Button>
          </DialogFooter>
        </DialogLayout>
      </Dialog>
      <Separator />
      <!-- @vue-generic {User} -->
      <AccountTable
        :path="open ? accountApi.path : ''"
        :revision="revision"
        :busy="busy"
        action="创建团队 / 管理"
        @unavailable="unavailable = $event"
      >
        <template #role="{ row }"
          ><div class="flex flex-wrap items-center gap-2">
            <Badge variant="secondary">{{
              row.admin ? "平台管理员" : "普通账号"
            }}</Badge>
            <StatusBadge v-if="row.disabled">已停用</StatusBadge
            ><StatusBadge v-else-if="row.mustChangePassword" tone="warning"
              >待改密</StatusBadge
            ><StatusBadge v-else tone="success">正常</StatusBadge>
          </div></template
        >
        <template #actions="{ row, disabled }"
          ><div class="flex items-center justify-center gap-3">
            <Switch
              :aria-label="'允许' + row.name + '创建团队'"
              :model-value="row.admin || row.canCreate"
              :disabled="disabled || row.admin || row.disabled"
              @update:model-value="grant(row, $event)"
            /><UserActions
              v-if="row.id !== user.id"
              :target="row"
              :disabled="disabled"
              @changed="revision++"
            /><span class="text-xs text-muted-foreground" v-else>本人</span>
          </div></template
        >
      </AccountTable>
      <AlertDialog
        :open="!!revoking"
        @update:open="!$event && (revoking = undefined)"
      >
        <DialogLayout confirmation>
          <AlertDialogHeader
            ><AlertDialogTitle
              >撤销创建团队权限？</AlertDialogTitle
            ></AlertDialogHeader
          >
          <DialogBody>
            <AlertDialogDescription class="wrap-anywhere"
              >「{{
                revoking?.name
              }}」将无法创建团队，个人空间和已加入团队的权限保持不变。</AlertDialogDescription
            >
          </DialogBody>
          <AlertDialogFooter
            ><AlertDialogCancel>取消</AlertDialogCancel>
            <Button
              variant="destructive"
              :disabled="busy || unavailable"
              @click="revoking && grant(revoking, false)"
              >确认撤销</Button
            >
          </AlertDialogFooter>
        </DialogLayout>
      </AlertDialog>
    </DialogLayout>
  </Dialog>
</template>
