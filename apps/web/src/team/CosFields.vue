<script setup lang="ts">
import {
  Field,
  FieldContent,
  FieldLabel,
  FieldDescription,
  FieldError,
  FieldSeparator,
} from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import type { StorageErrors, StorageForm, StorageSettings } from "./storage";

defineProps<{
  saved: StorageSettings;
  errors: StorageErrors;
  disabled: boolean;
}>();
const form = defineModel<StorageForm>({ required: true });

const location = [
  {
    name: "bucket",
    label: "存储桶名称（含 APPID）",
    example: "docs-1250000000",
  },
  { name: "region", label: "所属地域", example: "ap-guangzhou" },
  { name: "prefix", label: "目录前缀", example: "留空使用 yechuan" },
] as const;
const credentials = [
  { name: "secretId", label: "SecretId", example: "请输入密钥 ID" },
  { name: "secretKey", label: "SecretKey", example: "请输入密钥内容" },
  {
    name: "sessionToken",
    label: "SessionToken（选填）",
    example: "使用临时密钥时填写",
  },
] as const;
</script>
<template>
  <div class="grid min-w-0 gap-4 sm:grid-cols-2">
    <Field
      v-for="field in location"
      :key="field.name"
      class="min-w-0 gap-2"
      :class="{ 'sm:col-span-2': field.name === 'prefix' }"
      :data-invalid="!!errors[field.name]"
    >
      <FieldLabel :for="'cos-' + field.name">{{ field.label }}</FieldLabel>
      <Input
        :id="'cos-' + field.name"
        v-model="form[field.name]"
        :required="field.name !== 'prefix'"
        :placeholder="field.example"
        spellcheck="false"
        autocomplete="off"
        autocapitalize="none"
        :disabled="
          disabled || (saved.locationLocked && field.name !== 'prefix')
        "
        :aria-invalid="!!errors[field.name]"
        :aria-describedby="
          errors[field.name] ? 'cos-' + field.name + '-error' : undefined
        "
      />
      <FieldError
        v-if="errors[field.name]"
        :id="'cos-' + field.name + '-error'"
        >{{ errors[field.name] }}</FieldError
      >
    </Field>
    <FieldDescription v-if="saved.locationLocked" class="sm:col-span-2">
      已有云文件，桶名和地域已锁定。修改前缀后请保留原目录的读取权限。
    </FieldDescription>
    <FieldSeparator class="sm:col-span-2">访问密钥</FieldSeparator>
    <Field
      v-if="saved.credentialsSet"
      orientation="horizontal"
      class="sm:col-span-2"
    >
      <FieldContent class="min-w-0">
        <FieldLabel for="replace-cos-key">更换密钥</FieldLabel>
        <FieldDescription id="cos-key-status">{{
          form.replaceCredentials
            ? "填写新的访问密钥"
            : saved.hasSessionToken
              ? "沿用已保存的临时密钥"
              : "沿用已保存的密钥"
        }}</FieldDescription>
      </FieldContent>
      <Switch
        id="replace-cos-key"
        v-model="form.replaceCredentials"
        :disabled="disabled"
        aria-describedby="cos-key-status"
      />
    </Field>
    <template v-if="!saved.credentialsSet || form.replaceCredentials">
      <Field
        v-for="field in credentials"
        :key="field.name"
        class="min-w-0 gap-2"
        :class="{ 'sm:col-span-2': field.name === 'sessionToken' }"
        :data-invalid="!!errors[field.name]"
      >
        <FieldLabel :for="'cos-' + field.name">{{ field.label }}</FieldLabel>
        <Input
          :id="'cos-' + field.name"
          v-model="form[field.name]"
          type="password"
          :required="field.name !== 'sessionToken'"
          :placeholder="field.example"
          :disabled="disabled"
          spellcheck="false"
          autocomplete="new-password"
          autocapitalize="none"
          :aria-invalid="!!errors[field.name]"
          :aria-describedby="
            errors[field.name] ? 'cos-' + field.name + '-error' : undefined
          "
        />
        <FieldError
          v-if="errors[field.name]"
          :id="'cos-' + field.name + '-error'"
          >{{ errors[field.name] }}</FieldError
        >
      </Field>
      <FieldDescription v-if="saved.hasSessionToken" class="sm:col-span-2">
        更换密钥时，留空 SessionToken 会清除原临时令牌。
      </FieldDescription>
    </template>
  </div>
</template>
