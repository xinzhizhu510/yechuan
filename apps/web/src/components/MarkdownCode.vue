<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useMutationObserver, useObjectUrl } from "@vueuse/core";
import { Copy, Expand, SquareCode, Workflow } from "@lucide/vue";
import { Button } from "@/components/ui/button";
import { codeLanguageLabel } from "@/lib/codeHighlight";
import { drawFlowchart } from "@/lib/drawFlowchart";
import { vMarkdownScroll } from "@/lib/markdownScroll";
import type { Block } from "@/workspace";
import IconButton from "./IconButton.vue";

const props = defineProps<{
  block: Block;
  allowCopy?: boolean;
  copying?: boolean;
  live?: boolean;
}>();
const emit = defineEmits<{ copy: [text: string]; expand: []; resize: [] }>();
const diagram = computed(
  () => props.block.language?.toLowerCase() === "mermaid",
);
const source = ref(false);
const failed = ref(false);
const picture = ref<Blob>();
const url = useObjectUrl(picture);
const root = document.documentElement;
const theme = ref(root.classList.contains("dark"));
// 即时编辑器的块由 CodeMirror 独立挂载，与阅读页共用根元素上的主题。
useMutationObserver(
  () => (diagram.value ? root : null),
  () => {
    theme.value = root.classList.contains("dark");
  },
  { attributes: true, attributeFilter: ["class"] },
);
watch([() => props.block.code, () => props.allowCopy], () => {
  source.value = false;
});
watch(
  [diagram, () => props.block.code, theme],
  ([isDiagram, code], _, onCleanup) => {
    picture.value = undefined;
    failed.value = false;
    if (!isDiagram) return;
    const controller = new AbortController();

    const style = getComputedStyle(root);
    const token = (name: string) => style.getPropertyValue("--" + name).trim();
    const colors = {
      bg: token("card"),
      fg: token("foreground"),
      accent: token("primary"),
      line: token("primary"),
      surface: token("sidebar-accent"),
      border: token("primary"),
    };
    // 等待输入停顿再排版，分屏打字时不反复启动线程。
    const timer = window.setTimeout(async () => {
      const svg = await drawFlowchart(code ?? "", colors, controller.signal);
      if (controller.signal.aborted) return;
      if (svg) picture.value = new Blob([svg], { type: "image/svg+xml" });
      else failed.value = true;
    }, 150);
    onCleanup(() => {
      window.clearTimeout(timer);
      controller.abort();
    });
  },
  { immediate: true },
);
</script>
<template>
  <div class="min-w-0 overflow-hidden rounded-lg border bg-card">
    <div
      class="not-prose flex min-h-10 items-center justify-between gap-2 border-b bg-muted/60 py-1 pr-1.5 pl-3.5 text-xs text-muted-foreground"
    >
      <span class="flex min-w-0 items-center gap-2 font-medium text-foreground">
        <Workflow v-if="diagram" class="size-4 shrink-0 text-primary" />
        <SquareCode v-else class="size-4 shrink-0 text-primary" />
        <span class="truncate">{{
          diagram ? "Mermaid 流程图" : codeLanguageLabel(block.language)
        }}</span>
      </span>
      <div v-if="!live" class="flex items-center gap-1">
        <Button
          v-if="diagram && !failed && allowCopy"
          type="button"
          variant="ghost"
          size="sm"
          @click="source = !source"
        >
          {{ source ? "查看图形" : "查看源码" }}
        </Button>
        <IconButton
          v-if="diagram && url && !failed && !source"
          label="放大流程图"
          @click="emit('expand')"
          ><Expand
        /></IconButton>
        <IconButton
          v-if="allowCopy"
          label="复制代码"
          :disabled="copying"
          @click="emit('copy', block.code ?? '')"
          ><Copy
        /></IconButton>
      </div>
    </div>
    <div v-if="diagram && !source" class="not-prose">
      <div
        v-if="failed"
        role="status"
        class="px-4 py-3 text-sm text-muted-foreground"
      >
        未能绘制流程图，请检查 Mermaid 语法或简化图形。下方保留源码。
      </div>
      <img
        v-else-if="url"
        :src="url"
        class="mx-auto max-h-[65vh] max-w-full object-contain"
        alt="Mermaid 流程图"
        @load="emit('resize')"
        @error="failed = true"
      />
      <div
        v-else
        role="status"
        class="p-4 text-center text-sm text-muted-foreground"
      >
        正在绘制流程图…
      </div>
    </div>
    <div
      v-if="!diagram || source || failed"
      v-markdown-scroll="block.html"
      class="md-block md-code"
      v-html="block.html"
    />
  </div>
</template>
