<script setup lang="ts">
import { FileText } from "@lucide/vue";

defineProps<{ title: string; firstTitle?: string }>();
</script>

<template>
  <!-- 保留原文的一级标题和锚点。首行已是标题时，只补充不同的文档名。 -->
  <h1 v-if="!firstTitle" class="mb-(--md-heading-after)">
    <slot>{{ title }}</slot>
  </h1>
  <div
    v-else-if="firstTitle !== title.trim()"
    class="not-prose mb-3 flex min-w-0 items-start gap-2 text-sm text-muted-foreground"
  >
    <FileText class="mt-0.5 size-4 shrink-0" aria-hidden="true" />
    <span class="min-w-0 wrap-anywhere"
      ><span class="sr-only">文档名</span><slot>{{ title }}</slot></span
    >
  </div>
</template>
