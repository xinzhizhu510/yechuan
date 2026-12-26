<script setup lang="ts">
import { useField } from "vee-validate";
import {
  Field,
  FieldLabel,
  FieldDescription,
  FieldError,
} from "@/components/ui/field";
import CredentialInput from "./CredentialInput.vue";

const props = defineProps<{
  creating: boolean;
  prefix: string;
  disabled?: boolean;
  withIcons?: boolean;
  newPassword?: boolean;
}>();
const { value: name, errorMessage: nameError } = useField<string>(
  "name",
  (v) => {
    if (!v?.trim()) return "请输入账号";
    // 后端按 Unicode 字符计数，原生 maxlength 会把补充平面字符算成两个。
    if (Array.from(v.trim()).length > 64) return "账号不能超过 64 个字符。";
    return !/\p{Cc}/u.test(v.trim()) || "账号不能包含控制字符。";
  },
  { validateOnValueUpdate: false },
);
const { value: password, errorMessage: passwordError } = useField<string>(
  "password",
  (v) => {
    if (!v?.trim()) return "请输入密码";
    const size = new TextEncoder().encode(v).length;
    return (
      !props.creating ||
      (size >= 10 && size <= 72) ||
      "密码需为 10 至 72 字节，当前为 " + size + " 字节。"
    );
  },
  { validateOnValueUpdate: false },
);
</script>
<template>
  <Field class="min-h-23 gap-2" :data-invalid="!!nameError">
    <FieldLabel :for="prefix + '-name'">账号</FieldLabel>
    <CredentialInput
      kind="name"
      :plain="!withIcons"
      :id="prefix + '-name'"
      v-model="name"
      name="name"
      :disabled="disabled"
      required
      autocomplete="username"
      autocapitalize="none"
      spellcheck="false"
      placeholder="输入账号名"
      :aria-invalid="!!nameError"
      :aria-describedby="nameError ? prefix + '-name-error' : undefined"
    />
    <FieldError v-if="nameError" :id="prefix + '-name-error'">{{
      nameError
    }}</FieldError>
  </Field>
  <Field class="min-h-23 gap-2" :data-invalid="!!passwordError">
    <FieldLabel :for="prefix + '-password'">{{
      newPassword ? "新密码" : "密码"
    }}</FieldLabel>
    <CredentialInput
      kind="password"
      :plain="!withIcons"
      :id="prefix + '-password'"
      v-model="password"
      name="password"
      :disabled="disabled"
      required
      autocapitalize="none"
      spellcheck="false"
      :autocomplete="creating ? 'new-password' : 'current-password'"
      :placeholder="creating ? '设置密码' : '输入密码'"
      :aria-invalid="!!passwordError"
      :aria-describedby="
        passwordError
          ? prefix + '-password-error'
          : creating
            ? prefix + '-help'
            : undefined
      "
    />
    <FieldError v-if="passwordError" :id="prefix + '-password-error'">{{
      passwordError
    }}</FieldError>
    <FieldDescription v-else-if="creating" :id="prefix + '-help'"
      >密码长度为 10 至 72 字节。</FieldDescription
    >
  </Field>
</template>
