<script setup lang="ts">
import ActionLabel from "@/components/ActionLabel.vue";
import { ref, watch } from "vue";
import { ApiError, message, type User } from "@/api";
import { identityApi, passwordProblem } from "./api";
import { toast } from "@/lib/feedback";
import { useSubmit, focusInvalid } from "@/team/team";
import { Button } from "@/components/ui/button";
import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
} from "@/components/ui/field";
import CredentialInput from "@/components/CredentialInput.vue";

defineProps<{ inSettings?: boolean }>();
const emit = defineEmits<{ changed: [user: User] }>();
const current = ref(""),
  next = ref(""),
  repeat = ref("");
const currentError = ref(""),
  nextError = ref(""),
  repeatError = ref("");
const { busy, submit } = useSubmit((e) => {
  if (e instanceof ApiError && e.code === "invalid_current_password")
    currentError.value = e.message;
  else if (e instanceof ApiError && e.code === "invalid_password")
    nextError.value = e.message;
  else return toast.error(message(e));
  focusInvalid("password-form");
});
watch(current, () => (currentError.value = ""));
watch(next, () => (nextError.value = ""));
watch([next, repeat], () => (repeatError.value = ""));
function save() {
  currentError.value = current.value ? "" : "请输入当前密码。";
  nextError.value =
    passwordProblem(next.value) ||
    (next.value === current.value ? "新密码不能与原密码相同。" : "");
  repeatError.value = next.value === repeat.value ? "" : "两次密码不一致。";
  if (currentError.value || nextError.value || repeatError.value)
    return focusInvalid("password-form");
  submit(async (signal) => {
    const user = await identityApi.password(current.value, next.value, signal);
    if (signal.aborted) return;
    current.value = next.value = repeat.value = "";
    toast.success("密码已更换，其他设备已退出");
    emit("changed", user);
  });
}
</script>
<template>
  <form
    id="password-form"
    class="grid min-w-0 grid-cols-1"
    :class="inSettings ? 'gap-6' : 'gap-4'"
    novalidate
    @submit.prevent="save"
  >
    <Field class="min-h-23 gap-2" :data-invalid="!!currentError">
      <FieldLabel for="current-password">当前密码</FieldLabel>
      <CredentialInput
        id="current-password"
        kind="password"
        v-model="current"
        autocomplete="current-password"
        required
        :disabled="busy"
        :aria-invalid="!!currentError"
        :aria-describedby="currentError ? 'current-error' : undefined"
      />
      <FieldError v-if="currentError" id="current-error">{{
        currentError
      }}</FieldError>
    </Field>
    <Field class="min-h-23 gap-2" :data-invalid="!!nextError">
      <FieldLabel for="next-password">新密码</FieldLabel>
      <CredentialInput
        id="next-password"
        kind="password"
        v-model="next"
        autocomplete="new-password"
        required
        :disabled="busy"
        :aria-invalid="!!nextError"
        :aria-describedby="nextError ? 'next-error' : 'next-hint'"
      />
      <FieldError v-if="nextError" id="next-error">{{ nextError }}</FieldError>
      <FieldDescription v-else id="next-hint"
        >10 至 72 字节，不能与当前密码相同。</FieldDescription
      >
    </Field>
    <Field class="min-h-23 gap-2" :data-invalid="!!repeatError">
      <FieldLabel for="repeat-password">确认新密码</FieldLabel>
      <CredentialInput
        id="repeat-password"
        kind="password"
        v-model="repeat"
        autocomplete="new-password"
        required
        :disabled="busy"
        :aria-invalid="!!repeatError"
        :aria-describedby="repeatError ? 'repeat-error' : undefined"
      />
      <FieldError v-if="repeatError" id="repeat-error">{{
        repeatError
      }}</FieldError>
    </Field>
    <FieldDescription
      >保存后，其他设备将退出登录，原恢复码失效。可在账号安全中生成新码。</FieldDescription
    >
    <Button
      type="submit"
      :class="{ 'justify-self-start': inSettings }"
      :disabled="busy"
      ><ActionLabel :busy="busy" busy-label="正在保存…" label="更换密码"
    /></Button>
  </form>
</template>
