<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { Ellipsis } from "@lucide/vue";
import { ApiError, message, type User } from "@/api";
import {
  accountActions,
  identityApi,
  passwordProblem,
  type AccountAction,
} from "./api";
import { useSubmit, focusInvalid } from "@/team/team";
import { toast } from "@/lib/feedback";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  Dialog,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
} from "@/components/ui/field";
import DialogLayout from "@/components/DialogLayout.vue";
import DialogBody from "@/components/DialogBody.vue";
import CredentialInput from "@/components/CredentialInput.vue";
const props = defineProps<{ target: User; disabled: boolean }>();
const emit = defineEmits<{ changed: [] }>();
const open = ref(false),
  action = ref<AccountAction>("disable");
const id = computed(() => "manage-user-" + props.target.id);
const current = ref(""),
  next = ref(""),
  currentError = ref(""),
  nextError = ref("");
const effects: Record<AccountAction, string> = {
  disable:
    "该账号将在所有设备退出，无法使用个人空间和团队。其创建的分享、负责文集的分享和待处理邀请将被撤销。原有数据保留。",
  enable: "账号可重新登录。已撤销的分享和邀请不会自动恢复。",
  reset:
    "请先核验申请人的身份。重置后所有设备将退出，原恢复码失效，首次登录需更换临时密码。",
  promote: "该账号将可管理平台账号、团队和全站配置。现有会话将失效。",
  demote:
    "该账号将失去平台管理权限，现有会话将失效。个人空间及团队身份保持不变。",
};
const { busy, submit, cancel } = useSubmit((e) => {
  if (e instanceof ApiError && e.code === "invalid_current_password")
    currentError.value = e.message;
  else if (e instanceof ApiError && e.code === "invalid_password")
    nextError.value = e.message;
  else return toast.error(message(e));
  focusInvalid(id.value);
});
watch(current, () => (currentError.value = ""));
watch(next, () => (nextError.value = ""));
watch(
  () => props.disabled,
  (v) => {
    if (v) {
      open.value = false;
      cancel();
    }
  },
);
function begin(value: AccountAction) {
  current.value = next.value = currentError.value = nextError.value = "";
  action.value = value;
  open.value = true;
}
function save() {
  currentError.value = current.value ? "" : "请输入自己的当前密码。";
  nextError.value = action.value === "reset" ? passwordProblem(next.value) : "";
  if (props.disabled || currentError.value || nextError.value)
    return focusInvalid(id.value);
  submit(async (signal) => {
    await identityApi.manage(
      props.target.id,
      action.value,
      current.value,
      next.value,
      signal,
    );
    if (signal.aborted) return;
    open.value = false;
    emit("changed");
    toast.success(accountActions[action.value] + "成功");
  });
}
</script>
<template>
  <DropdownMenu>
    <DropdownMenuTrigger as-child>
      <Button
        type="button"
        size="icon-sm"
        variant="ghost"
        :disabled="disabled || busy"
        :aria-label="'管理账号 ' + target.name"
        ><Ellipsis
      /></Button>
    </DropdownMenuTrigger>
    <DropdownMenuContent align="end">
      <DropdownMenuItem
        v-if="!target.admin && !target.disabled"
        @select="begin('reset')"
        >重置密码</DropdownMenuItem
      >
      <DropdownMenuItem
        v-if="!target.disabled"
        @select="begin(target.admin ? 'demote' : 'promote')"
        >{{
          target.admin ? "撤销管理员权限" : "设为平台管理员"
        }}</DropdownMenuItem
      >
      <DropdownMenuItem
        @select="begin(target.disabled ? 'enable' : 'disable')"
        >{{ target.disabled ? "恢复账号" : "停用账号" }}</DropdownMenuItem
      >
    </DropdownMenuContent>
  </DropdownMenu>
  <Dialog :open="open" @update:open="!busy && (open = $event)">
    <DialogLayout
      :size="action === 'reset' ? 'form' : 'compact'"
      :show-close-button="!busy"
      @close-auto-focus="current = next = ''"
    >
      <DialogHeader class="min-w-0 pr-6">
        <DialogTitle class="wrap-anywhere"
          >{{ accountActions[action] }} · {{ target.name }}</DialogTitle
        >
        <DialogDescription>{{ effects[action] }}</DialogDescription>
      </DialogHeader>
      <DialogBody class="flex-1">
        <form :id="id" novalidate @submit.prevent="save" class="grid gap-4 p-1">
          <Field :data-invalid="!!currentError">
            <FieldLabel :for="id + '-current'">我的管理员密码</FieldLabel>
            <CredentialInput
              kind="password"
              v-model="current"
              :id="id + '-current'"
              autocomplete="current-password"
              :disabled="busy"
              required
              :aria-invalid="!!currentError"
              :aria-describedby="
                currentError ? id + '-current-error' : undefined
              "
            />
            <FieldError v-if="currentError" :id="id + '-current-error'">{{
              currentError
            }}</FieldError>
          </Field>
          <Field v-if="action === 'reset'" :data-invalid="!!nextError">
            <FieldLabel :for="id + '-new'">对方的临时密码</FieldLabel>
            <CredentialInput
              kind="password"
              v-model="next"
              :id="id + '-new'"
              autocomplete="new-password"
              :disabled="busy"
              required
              :aria-invalid="!!nextError"
              :aria-describedby="nextError ? id + '-new-error' : id + '-hint'"
            />
            <FieldError v-if="nextError" :id="id + '-new-error'">{{
              nextError
            }}</FieldError>
            <FieldDescription v-else :id="id + '-hint'"
              >密码长度为 10 至 72 字节。</FieldDescription
            >
          </Field>
        </form>
      </DialogBody>
      <DialogFooter>
        <Button
          type="button"
          variant="outline"
          :disabled="busy"
          @click="open = false"
          >取消</Button
        >
        <Button
          type="submit"
          :form="id"
          :variant="
            action === 'disable' || action === 'demote'
              ? 'destructive'
              : 'default'
          "
          :disabled="busy || disabled"
          >确认{{ accountActions[action] }}</Button
        >
      </DialogFooter>
    </DialogLayout>
  </Dialog>
</template>
