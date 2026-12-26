<script setup lang="ts">
import { Field, FieldLabel } from "@/components/ui/field";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@/components/ui/select";
import type { Registration } from "./api";
defineProps<{ disabled: boolean }>();
const mode = defineModel<Registration>({ required: true });
</script>
<template>
  <Field>
    <FieldLabel for="registration-choice">注册方式</FieldLabel>
    <Select v-model="mode" :disabled="disabled">
      <SelectTrigger id="registration-choice" class="w-full"
        ><SelectValue
      /></SelectTrigger>
      <SelectContent>
        <SelectItem value="open">开放个人注册</SelectItem>
        <SelectItem value="invite">仅限团队邀请</SelectItem>
        <SelectItem value="closed">仅平台管理员开通</SelectItem>
      </SelectContent></Select
    >
  </Field>
</template>
