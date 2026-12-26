<script setup lang="ts">
import { ref } from "vue";
import { ApiError, message } from "@/api";
import { identityApi } from "./api";
import { focusInvalid, useSubmit } from "@/team/team";
import { toast } from "@/lib/feedback";
import { vMotion } from "@/lib/motion";
import { Button } from "@/components/ui/button";
import {
  Field,
  FieldLabel,
  FieldError,
  FieldDescription,
} from "@/components/ui/field";
import CredentialInput from "@/components/CredentialInput.vue";
import RecoveryCode from "./RecoveryCode.vue";
const recovery = ref(""),
  current = ref(""),
  currentError = ref("");
const { busy, submit } = useSubmit((e) => {
  if (!(e instanceof ApiError) || e.code !== "invalid_current_password")
    return toast.error(message(e));
  currentError.value = e.message;
  focusInvalid("rotate-recovery");
});
function rotate() {
  if (!current.value) {
    currentError.value = "请输入当前密码。";
    return focusInvalid("rotate-recovery");
  }
  currentError.value = "";
  submit(async (signal) => {
    const reply = await identityApi.recovery(current.value, signal);
    if (signal.aborted) return;
    current.value = "";
    recovery.value = reply.recoveryCode;
  });
}
</script>
<template>
  <div v-if="recovery" v-motion:layout class="grid gap-3">
    <RecoveryCode :code="recovery" />
    <Button
      type="button"
      variant="outline"
      class="justify-self-start"
      @click="recovery = ''"
      >已保存，隐藏恢复码</Button
    >
  </div>
  <form
    v-else
    id="rotate-recovery"
    novalidate
    class="grid min-w-0 grid-cols-1 gap-6"
    @submit.prevent="rotate"
  >
    <Field :data-invalid="!!currentError">
      <FieldLabel for="verify-password">当前密码</FieldLabel>
      <CredentialInput
        id="verify-password"
        kind="password"
        v-model="current"
        autocomplete="current-password"
        :disabled="busy"
        required
        :aria-invalid="!!currentError"
        :aria-describedby="currentError ? 'rotate-error' : 'rotate-hint'"
        @input="currentError = ''"
      />
      <FieldError id="rotate-error" v-if="currentError">{{
        currentError
      }}</FieldError>
      <FieldDescription v-else id="rotate-hint"
        >请输入当前密码验证身份。生成后旧恢复码将失效。</FieldDescription
      >
    </Field>
    <Button
      type="submit"
      variant="outline"
      class="justify-self-start"
      :disabled="busy || !current"
      >生成新恢复码</Button
    >
  </form>
</template>
