<script setup lang="ts">
import InlinePager from "@/components/InlinePager.vue";
import { computed } from "vue";
import { Input } from "@/components/ui/input";
import { Field, FieldLabel, FieldError } from "@/components/ui/field";
import { Button } from "@/components/ui/button";
import OptionSelect from "@/components/OptionSelect.vue";
import { SelectItem } from "@/components/ui/select";
import { useServerPagination } from "@/composables/useServerPagination";
import { message } from "@/api";
import { toast } from "@/lib/feedback";
import LoadError from "@/components/LoadError.vue";
import { useSpaces } from "./context";
import { spacesApi, spacePath, type Member } from "./api";
const selected = defineModel<string>({ required: true });
defineProps<{ fieldError?: string }>();
const { current: space, user } = useSpaces();
const {
  rows,
  keyword,
  unavailable,
  search,
  page,
  pageCount,
  loading,
  changePage,
  error,
  load,
  refreshError,
} = useServerPagination<Member>(
  () => spacePath(space.value.id) + "/members",
  spacesApi.page,
  toast.error,
  undefined,
  message,
);
const choices = computed(() =>
  rows.value.filter(
    (m) => m.id !== user.value.id && m.status === "active" && !m.disabled,
  ),
);
function filter() {
  selected.value = "";
  void search();
}
function move(p: number) {
  selected.value = "";
  void changePage(p);
}
</script>
<template>
  <Field :data-invalid="!!fieldError">
    <FieldLabel for="recipient">接收人</FieldLabel>
    <div class="flex gap-2">
      <Input
        v-model="keyword"
        aria-label="按昵称或账号查找接收人"
        placeholder="搜索昵称或账号"
        maxlength="64"
        @keydown.enter.prevent="!$event.isComposing && filter()"
      /><Button
        type="button"
        :disabled="loading"
        variant="outline"
        @click="filter"
        >搜索</Button
      >
    </div>
    <LoadError v-if="error" :error="error" :loading="loading" @retry="load" />
    <OptionSelect
      v-else
      id="recipient"
      :model-value="selected"
      clearable
      aria-label="接收人"
      @update:model-value="selected = String($event ?? '')"
      :disabled="unavailable || !choices.length"
      :aria-invalid="!!fieldError"
      :aria-describedby="fieldError ? 'recipient-error' : undefined"
      required
      :placeholder="
        loading
          ? '正在加载成员…'
          : choices.length
            ? '请选择本团队其他成员'
            : '本页没有可接收的成员'
      "
    >
      <SelectItem v-for="item in choices" :key="item.id" :value="item.id"
        >{{ item.nickname }} · {{ item.name }}</SelectItem
      >
    </OptionSelect>
    <InlinePager
      v-if="!error"
      :page="page"
      :page-count="pageCount"
      :disabled="unavailable"
      :loading="loading && !rows.length"
      @page="move"
    />
    <FieldError v-if="fieldError" id="recipient-error">{{
      fieldError
    }}</FieldError>
    <Button
      v-if="refreshError"
      type="button"
      variant="outline"
      :disabled="loading"
      @click="load"
      >重新加载</Button
    >
  </Field>
</template>
