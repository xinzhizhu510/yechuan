<script setup lang="ts">
import { computed, ref, shallowRef, watch } from "vue";
import { ArrowRight } from "@lucide/vue";
import { useForm } from "vee-validate";
import { ApiError, message, type User } from "@/api";
import {
  Field,
  FieldError,
  FieldLabel,
  FieldDescription,
} from "@/components/ui/field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import CredentialsFields from "@/components/CredentialsFields.vue";
import CredentialInput from "@/components/CredentialInput.vue";
import { spacesApi, type Invite } from "@/spaces/api";
import { parseInvite } from "@/spaces/model";
import { toast } from "@/lib/feedback";
import { vMotion } from "@/lib/motion";
import { focusInvalid, useSubmit } from "@/team/team";
import { identityApi, nicknameProblem, type RegistrationResult } from "./api";
import RecoveryCode from "./RecoveryCode.vue";

const props = defineProps<{
  recover: boolean;
  inviteCode?: string;
  invitationOnly: boolean;
}>();
const emit = defineEmits<{
  back: [];
  authenticated: [user: User];
  invite: [code: string];
  pending: [busy: boolean];
}>();
const result = shallowRef<RegistrationResult>();
const invite = shallowRef<Invite>();
const code = ref(props.inviteCode ?? "");
const codeError = ref("");
const inviteMode = computed(
  () => !props.recover && (props.invitationOnly || !!props.inviteCode),
);
const previewing = computed(() => inviteMode.value && !invite.value);
const nickname = ref(""),
  confirm = ref(""),
  recovery = ref("");
const nicknameError = ref(""),
  confirmError = ref(""),
  recoveryError = ref("");
const { handleSubmit, values, setFieldError, resetForm } = useForm<{
  name: string;
  password: string;
}>({ initialValues: { name: "", password: "" } });
const { submit, busy, cancel } = useSubmit((e) => {
  if (!(e instanceof ApiError)) return toast.error(message(e));
  if (e.code === "invalid_name" || e.code === "name_taken")
    setFieldError("name", e.message);
  else if (e.code === "invalid_password") setFieldError("password", e.message);
  else if (e.code === "invalid_nickname") nicknameError.value = e.message;
  else {
    if (e.code === "invite_required") invite.value = undefined;
    // 找回密码时服务端统一报告账号或恢复码无效，不能只标记恢复码。
    return toast.error(e.message);
  }
  focusInvalid("onboarding");
});
watch(busy, (v) => emit("pending", v));
watch(nickname, () => (nicknameError.value = ""));
watch([confirm, () => values.password], () => (confirmError.value = ""));
watch(recovery, () => (recoveryError.value = ""));
watch(
  () => [values.name, values.password],
  () => {
    setFieldError("name", undefined);
    setFieldError("password", undefined);
  },
);
function preview() {
  const parsed = parseInvite(code.value);
  if (!parsed) {
    codeError.value = "请填写正确的团队邀请链接或邀请码。";
    return focusInvalid("invite-preview");
  }
  codeError.value = "";
  submit(async (signal) => {
    const value = await spacesApi.preview(parsed, signal);
    if (signal.aborted) return;
    if (value.status !== "pending") {
      toast.error("邀请已失效，请联系团队管理员重新邀请。");
      return;
    }
    if (value.kind === "target") {
      toast.error("这是定向邀请，请使用受邀账号登录。");
      return;
    }
    invite.value = value;
  });
}
watch(
  () => props.inviteCode,
  (v) => {
    if (result.value || props.recover) return;
    cancel();
    invite.value = undefined;
    codeError.value = "";
    code.value = v ?? "";
    if (code.value) preview();
  },
  { immediate: true },
);
const send = handleSubmit(
  ({ name, password }) => {
    confirmError.value = password === confirm.value ? "" : "两次密码不一致。";
    if (props.recover) {
      recoveryError.value = recovery.value.trim() ? "" : "请填写恢复码。";
    } else nicknameError.value = nicknameProblem(nickname.value);
    if (confirmError.value || nicknameError.value || recoveryError.value) {
      focusInvalid("onboarding");
      return;
    }
    return submit(async (signal) => {
      const credentials = { name: name.trim(), password };
      if (props.recover) {
        await identityApi.recover(
          { ...credentials, recoveryCode: recovery.value.trim() },
          signal,
        );
        if (signal.aborted) return;
        toast.success("密码已重置，请使用新密码登录");
        emit("back");
        return;
      }
      const inviteCode = invite.value ? parseInvite(code.value) : "";
      const created = await identityApi.register(
        { ...credentials, nickname: nickname.value.trim(), inviteCode },
        signal,
      );
      if (signal.aborted) return;
      result.value = created;
      resetForm();
      confirm.value = "";
      if (inviteCode) emit("invite", inviteCode);
    });
  },
  () => focusInvalid("onboarding"),
);
</script>
<template>
  <div v-if="result" v-motion:layout class="grid gap-5">
    <RecoveryCode :code="result.recoveryCode" />
    <Button type="button" size="lg" @click="emit('authenticated', result.user)"
      >{{ invite ? "已保存，查看邀请" : "已保存，进入个人空间" }}<ArrowRight
    /></Button>
  </div>
  <div v-else v-motion:layout.change="previewing" class="grid gap-4">
    <form
      v-if="previewing"
      id="invite-preview"
      class="grid gap-5"
      novalidate
      @submit.prevent="preview"
    >
      <Field class="min-h-23 gap-2" :data-invalid="!!codeError">
        <FieldLabel for="invite-code">团队邀请码</FieldLabel>
        <Input
          id="invite-code"
          v-model="code"
          autocomplete="off"
          :disabled="busy"
          placeholder="粘贴邀请链接或邀请码"
          required
          :aria-invalid="!!codeError"
          :aria-describedby="codeError ? 'invite-code-error' : undefined"
          @update:model-value="codeError = ''"
        />
        <FieldError v-if="codeError" id="invite-code-error">{{
          codeError
        }}</FieldError>
      </Field>
      <Button type="submit" size="lg" :disabled="busy"
        >{{ busy ? "正在验证…" : "验证邀请" }}<ArrowRight
      /></Button>
    </form>
    <form
      v-else
      id="onboarding"
      class="grid gap-2"
      novalidate
      @submit.prevent="send"
    >
      <Alert v-if="invite">
        <AlertTitle class="wrap-anywhere"
          >{{ invite.spaceName }} · {{ invite.spaceCode }}</AlertTitle
        >
        <AlertDescription>{{
          invite.kind === "review"
            ? "注册后可申请加入，需等待管理员审批。"
            : "注册后请确认是否加入团队。"
        }}</AlertDescription>
      </Alert>
      <Field
        class="min-h-23 gap-2"
        v-if="recover"
        :data-invalid="!!recoveryError"
      >
        <FieldLabel for="recovery-code">一次性恢复码</FieldLabel>
        <Input
          id="recovery-code"
          v-model="recovery"
          type="password"
          autocomplete="off"
          :disabled="busy"
          required
          :aria-invalid="!!recoveryError"
          :aria-describedby="recoveryError ? 'recovery-error' : undefined"
        />
        <FieldError v-if="recoveryError" id="recovery-error">{{
          recoveryError
        }}</FieldError>
      </Field>
      <CredentialsFields
        prefix="onboarding"
        creating
        :new-password="recover"
        with-icons
        :disabled="busy"
      />
      <Field class="min-h-23 gap-2" :data-invalid="!!confirmError">
        <FieldLabel for="confirm-password">确认密码</FieldLabel>
        <CredentialInput
          id="confirm-password"
          kind="password"
          v-model="confirm"
          required
          :disabled="busy"
          autocomplete="new-password"
          placeholder="再输入一次密码"
          :aria-invalid="!!confirmError"
          :aria-describedby="confirmError ? 'confirm-error' : undefined"
        />
        <FieldError v-if="confirmError" id="confirm-error">{{
          confirmError
        }}</FieldError>
      </Field>
      <Field
        class="min-h-23 gap-2"
        v-if="!recover"
        :data-invalid="!!nicknameError"
      >
        <FieldLabel for="onboarding-nickname">昵称（选填）</FieldLabel>
        <Input
          id="onboarding-nickname"
          v-model="nickname"
          :disabled="busy"
          autocomplete="nickname"
          placeholder="留空时使用账号名"
          :aria-invalid="!!nicknameError"
          :aria-describedby="
            nicknameError ? 'nickname-error' : 'nickname-description'
          "
        />
        <FieldError id="nickname-error" v-if="nicknameError">{{
          nicknameError
        }}</FieldError>
        <FieldDescription id="nickname-description" v-else class="wrap-anywhere"
          >显示名称为「{{
            nickname.trim() || values.name?.trim() || "账号名"
          }}」</FieldDescription
        >
      </Field>
      <Button type="submit" size="lg" :disabled="busy"
        >{{ busy ? "正在提交…" : recover ? "重置密码" : "注册并进入"
        }}<ArrowRight
      /></Button>
    </form>
    <Button type="button" variant="link" :disabled="busy" @click="emit('back')"
      >返回登录</Button
    >
  </div>
</template>
