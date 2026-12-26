<script setup lang="ts">
import { ref, computed, onMounted, watch } from "vue";
import { SearchCursor } from "@codemirror/search";
import type { EditorView } from "@codemirror/view";
import { ChevronUp, ChevronDown, X } from "@lucide/vue";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  InputGroup,
  InputGroupInput,
  InputGroupAddon,
} from "@/components/ui/input-group";
import { Kbd } from "@/components/ui/kbd";
import IconButton from "@/components/IconButton.vue";
const props = defineProps<{
  view: EditorView;
  body: string;
  disabled: boolean;
}>();
const emit = defineEmits<{ close: [] }>();
const needle = ref(
  props.view.state
    .sliceDoc(
      props.view.state.selection.main.from,
      props.view.state.selection.main.to,
    )
    .split("\n")[0],
);
const input = ref<InstanceType<typeof InputGroupInput>>();
function focus() {
  input.value?.$el.focus();
  input.value?.$el.select();
}
defineExpose({ focus });
function keydown(event: KeyboardEvent) {
  if (event.isComposing || event.keyCode === 229) return;
  if (event.key === "Escape") {
    event.preventDefault();
    emit("close");
  } else if (event.key === "Enter" && event.target === input.value?.$el) {
    event.preventDefault();
    locate(event.shiftKey ? -1 : 1);
  } else if (
    (event.ctrlKey || event.metaKey) &&
    !event.shiftKey &&
    event.key.toLowerCase() === "f"
  ) {
    event.preventDefault();
    focus();
  }
}
const replacement = ref(""),
  index = ref(0);
const matches = computed(() => {
  if (!needle.value || !props.body) return [];
  return Array.from(new SearchCursor(props.view.state.doc, needle.value));
});
function locate(delta = 0) {
  const count = matches.value.length;
  if (!count) return;
  index.value = (index.value + delta + count) % count;
  const { from, to } = matches.value[index.value];
  props.view.dispatch({
    selection: { anchor: from, head: to },
    scrollIntoView: true,
  });
}
function replace(all: boolean) {
  const item = matches.value[index.value];
  if (!item || props.disabled) return;
  props.view.dispatch({
    changes: (all ? matches.value : [item]).map(({ from, to }) => ({
      from,
      to,
      insert: replacement.value,
    })),
    userEvent: "input.replace",
  });
}
watch(matches, () => {
  index.value = 0;
  locate();
});
onMounted(() => {
  requestAnimationFrame(focus);
  locate();
});
</script>
<template>
  <div class="flex flex-wrap items-center gap-1 px-3 py-2" @keydown="keydown">
    <InputGroup class="w-44">
      <InputGroupInput
        ref="input"
        v-model="needle"
        aria-label="查找内容"
        placeholder="文内查找"
      />
      <InputGroupAddon align="inline-end"><Kbd>Enter</Kbd></InputGroupAddon>
    </InputGroup>
    <span
      role="status"
      class="w-28 shrink-0 text-center text-xs whitespace-nowrap text-muted-foreground tabular-nums"
      >{{ matches.length ? index + 1 : 0 }} / {{ matches.length }}</span
    >
    <IconButton label="上一处" :disabled="!matches.length" @click="locate(-1)"
      ><ChevronUp
    /></IconButton>
    <IconButton label="下一处" :disabled="!matches.length" @click="locate(1)"
      ><ChevronDown
    /></IconButton>
    <Input
      v-model="replacement"
      class="w-36"
      aria-label="替换内容"
      placeholder="替换为"
    />
    <Button
      variant="outline"
      size="sm"
      :disabled="disabled || !matches.length"
      @click="replace(false)"
      >替换</Button
    >
    <Button
      variant="outline"
      size="sm"
      :disabled="disabled || !matches.length"
      @click="replace(true)"
      >全部替换</Button
    >
    <IconButton label="关闭查找" @click="emit('close')"><X /></IconButton>
  </div>
</template>
