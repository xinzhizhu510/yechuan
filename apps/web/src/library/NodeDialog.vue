<script setup lang="ts">
import { computed, ref, watch } from "vue";
import DialogLayout from "@/components/DialogLayout.vue";
import DialogBody from "@/components/DialogBody.vue";
import {
  Dialog,
  DialogHeader,
  DialogFooter,
  DialogTitle,
  DialogDescription,
} from "@/components/ui/dialog";
import {
  Field,
  FieldError,
  FieldLabel,
  FieldGroup,
} from "@/components/ui/field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import TreeSelect from "@/components/TreeSelect.vue";
import FormError from "@/components/FormError.vue";
import { entryOptions, destinations, type Command, type Entry } from "./model";
const props = defineProps<{
  open: boolean;
  cmd: Command;
  node?: Entry;
  entries: Entry[];
  busy: boolean;
  unavailable: boolean;
  writeReview: string;
}>();
const emit = defineEmits<{
  close: [];
  checkWrite: [];
  refresh: [];
  confirm: [title: string, parentId: string];
}>();
const title = ref(props.cmd === "rename" ? (props.node?.title ?? "") : "");
const parent = ref(props.node?.parentId ?? "");
const labels: Record<Command, string> = {
  folder: "新建目录",
  doc: "新建文档",
  rename: "重命名",
  move: "移动到",
  copy: "复制到",
  up: "上移",
  down: "下移",
  star: "收藏",
  delete: "移入回收站",
  restore: "恢复",
  publish: "发布",
  submit: "提交审核",
  withdraw: "撤下",
  approve: "通过并发布",
  reject: "驳回",
  revert: "恢复为草稿",
};
const details = computed<Partial<Record<Command, string>>>(() => ({
  folder: "目录名称对文集成员立即可见。",
  doc: "新文档将保存为草稿，发布后阅读者才能看到。",
  delete: "下级内容将一并移入回收站，待审核版本会被取消。",
  restore: "同时恢复本次删除的子项，原来已发布的内容将重新可见。",
  copy: "复制整棵子树。文档副本保存为独立草稿。",
  move: "下级内容将一同移动。",
  withdraw: "阅读者将无法再查看这篇文档，待审核版本也会取消。",
  publish: "当前草稿将对文集阅读者可见。",
  submit: "将此版本送审。后续编辑不会改变已提交的内容。",
  rename:
    props.node?.kind === "doc"
      ? "新标题将保存到草稿。"
      : "目录改名后立即生效。",
}));
watch(
  () => props.open,
  (show) => {
    if (!show) return;
    title.value = props.cmd === "rename" ? (props.node?.title ?? "") : "";
    parent.value = props.node?.parentId ?? "";
  },
);
const choices = computed(() => [
  { label: "文集根目录", value: "" },
  ...entryOptions(
    props.entries,
    props.node ? destinations(props.entries, props.node) : [],
  ),
]);
const needsName = computed(() =>
  ["doc", "folder", "rename"].includes(props.cmd),
);
const invalidName = computed(
  () =>
    needsName.value &&
    !!title.value &&
    (!title.value.trim() || /\p{Cc}/u.test(title.value.trim())),
);
function submit() {
  if (
    props.unavailable ||
    props.writeReview ||
    props.busy ||
    invalidName.value ||
    (needsName.value && !title.value.trim())
  )
    return;
  emit("confirm", title.value.trim(), parent.value);
}
</script>
<template>
  <Dialog :open="open" @update:open="!$event && !busy && emit('close')">
    <DialogLayout
      :size="needsName || cmd === 'move' || cmd === 'copy' ? 'compact' : 'auto'"
      :show-close-button="!busy"
    >
      <DialogHeader>
        <DialogTitle>{{ labels[cmd] }}</DialogTitle>
      </DialogHeader>
      <DialogBody class="flex-auto">
        <form
          id="node-action"
          novalidate
          class="grid min-w-0 gap-4 p-1"
          @submit.prevent="submit"
        >
          <DialogDescription class="wrap-anywhere"
            ><template v-if="node"
              >{{ cmd === "doc" || cmd === "folder" ? "上级" : "" }}「{{
                node.title
              }}」 · </template
            >{{ details[cmd] }}</DialogDescription
          >
          <FieldGroup>
            <Field v-if="needsName" :data-invalid="invalidName">
              <FieldLabel for="node-name">{{
                cmd === "folder"
                  ? "目录名称"
                  : cmd === "doc"
                    ? "文档标题"
                    : "新名称"
              }}</FieldLabel>
              <Input
                id="node-name"
                v-model="title"
                :disabled="busy"
                required
                maxlength="255"
                :aria-invalid="invalidName"
                :aria-describedby="invalidName ? 'node-name-error' : undefined"
              />
              <FieldError v-if="invalidName" id="node-name-error"
                >名称不能只包含空格或含有控制字符。</FieldError
              >
            </Field>
            <Field v-if="cmd === 'copy' || cmd === 'move'">
              <FieldLabel for="destination">目标位置</FieldLabel>
              <TreeSelect
                id="destination"
                v-model="parent"
                placeholder="选择目标位置"
                :options="choices"
                :disabled="busy"
            /></Field>
          </FieldGroup>
        </form>
      </DialogBody>
      <FormError kind="review" v-if="writeReview" :message="writeReview" />
      <Button
        v-else-if="unavailable"
        variant="outline"
        size="sm"
        @click="emit('refresh')"
        >重新加载文集列表</Button
      >
      <DialogFooter>
        <Button variant="outline" :disabled="busy" @click="emit('close')"
          >取消</Button
        >
        <Button v-if="writeReview" :disabled="busy" @click="emit('checkWrite')"
          >关闭并重新加载</Button
        >
        <Button
          v-else
          type="submit"
          form="node-action"
          :variant="
            ['delete', 'withdraw'].includes(cmd) ? 'destructive' : 'default'
          "
          :disabled="
            busy || unavailable || invalidName || (needsName && !title.trim())
          "
          >{{
            cmd === "doc" || cmd === "folder"
              ? "创建"
              : cmd === "rename"
                ? "保存"
                : cmd === "copy"
                  ? "复制"
                  : cmd === "move"
                    ? "移动"
                    : labels[cmd]
          }}</Button
        >
      </DialogFooter>
    </DialogLayout>
  </Dialog>
</template>
