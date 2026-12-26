<script setup lang="ts">
import { ref, computed, watch } from "vue";
import DialogLayout from "@/components/DialogLayout.vue";
import DialogBody from "@/components/DialogBody.vue";
import {
  Dialog,
  DialogTitle,
  DialogHeader,
  DialogDescription,
  DialogFooter,
} from "@/components/ui/dialog";
import { Field, FieldError, FieldLabel } from "@/components/ui/field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import TreeSelect from "@/components/TreeSelect.vue";
import type { Entry } from "@/library/model";
import { entryOptions } from "@/library/model";
const props = defineProps<{
  open: boolean;
  internal: boolean;
  unavailable: boolean;
  book: string;
  entries: Entry[];
  selected: string;
}>();
const emit = defineEmits<{
  insert: [label: string, url: string];
  close: [];
  closed: [];
}>();
const label = ref(props.selected),
  url = ref(""),
  picked = ref(""),
  touched = ref(false);
const docs = computed(() =>
  props.entries.filter((x) => x.kind === "doc" && !x.deleted),
);
watch(
  () => props.open,
  (show) => {
    if (show) {
      label.value = props.selected;
      url.value = "";
      picked.value = "";
      touched.value = false;
    }
  },
);
const choices = computed(() => entryOptions(props.entries, docs.value));
const doc = computed(() => docs.value.find((d) => d.id === picked.value));
const valid = computed(() =>
  props.internal
    ? !!doc.value
    : /^(https?:\/\/|mailto:)[^\s<>]+$/i.test(url.value.trim()),
);
function apply() {
  touched.value = true;
  if (!valid.value || props.unavailable) return;
  const href = doc.value
    ? "#book/" + props.book + "/" + doc.value.id
    : url.value.trim();
  emit("insert", label.value.trim() || doc.value?.title || href, href);
}
</script>
<template>
  <Dialog :open="open" @update:open="!$event && emit('close')">
    <DialogLayout size="compact" @close-auto-focus.prevent="emit('closed')">
      <DialogHeader
        ><DialogTitle>{{ internal ? "引用文档" : "插入链接" }}</DialogTitle>
        <DialogDescription>{{
          internal
            ? "仅显示当前文集中可访问的文档。阅读时将重新检查权限。"
            : "支持 HTTPS、HTTP 和 mailto 链接。"
        }}</DialogDescription></DialogHeader
      >
      <DialogBody class="flex-1">
        <form
          id="insert-link"
          novalidate
          class="grid gap-4 p-1"
          @submit.prevent="apply"
        >
          <Field
            ><FieldLabel for="link-label">显示文字</FieldLabel
            ><Input
              id="link-label"
              v-model="label"
              :placeholder="doc?.title || '默认使用链接地址'"
          /></Field>
          <Field v-if="internal"
            ><FieldLabel for="link-node">选择文档</FieldLabel
            ><TreeSelect
              id="link-node"
              v-model="picked"
              placeholder="选择文档"
              :options="choices"
          /></Field>
          <Field v-else :data-invalid="touched && !valid"
            ><FieldLabel for="link-address">链接地址</FieldLabel
            ><Input
              id="link-address"
              v-model="url"
              placeholder="https://"
              :aria-invalid="touched && !valid"
              :aria-describedby="
                touched && !valid ? 'link-address-error' : undefined
              "
              @blur="touched = true"
            /><FieldError v-if="touched && !valid" id="link-address-error"
              >请输入以 https://、http:// 或 mailto:
              开头的有效地址。</FieldError
            ></Field
          >
        </form>
      </DialogBody>
      <DialogFooter
        ><Button type="button" variant="outline" @click="emit('close')"
          >取消</Button
        ><Button
          type="submit"
          form="insert-link"
          :disabled="!valid || unavailable"
          >插入</Button
        ></DialogFooter
      >
    </DialogLayout>
  </Dialog>
</template>
