<script setup lang="ts">
import { computed } from "vue";
import type { Book } from "@/api";
import TreeSelect from "@/components/TreeSelect.vue";

const props = defineProps<{ books: Book[]; disabled?: boolean }>();
const bookId = defineModel<string>({ required: true });
const options = computed(() => [
  { value: "", label: "全部可见文集" },
  ...props.books
    .filter((book) => !book.deleted)
    .map((book) => ({
      value: book.id,
      label: book.group ? book.group + " / " + book.name : book.name,
    })),
]);
</script>
<template>
  <TreeSelect
    v-model="bookId"
    :options="options"
    :disabled="disabled"
    :placeholder="
      bookId && !options.some((item) => item.value === bookId)
        ? '已失效的文集'
        : '限定文集'
    "
  />
</template>
