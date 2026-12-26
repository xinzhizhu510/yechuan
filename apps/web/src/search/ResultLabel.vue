<script setup lang="ts">
import { computed } from "vue";
import { BookOpen, Folder, FileText } from "@lucide/vue";
import { Badge } from "@/components/ui/badge";
import { sourceLabel, type Hit } from "./model";
import HighlightText from "./HighlightText.vue";
const props = defineProps<{ hit: Hit; terms: string[]; compact?: boolean }>();
const highlights = computed(() => [
  ...props.terms,
  ...props.hit.matches.flatMap((m) => m.highlights ?? []),
]);
const methods = computed(() => [
  ...new Set(
    props.hit.matches
      .map((m) => m.mode)
      .filter((m) => m === "pinyin" || m === "fuzzy"),
  ),
]);
const icons = { book: BookOpen, folder: Folder, doc: FileText };
</script>
<template>
  <component :is="icons[hit.kind]" class="mt-1 self-start" />
  <span class="flex min-w-0 flex-1 flex-col gap-1 text-left">
    <span class="flex items-center gap-2">
      <span class="min-w-0 flex-1 truncate font-medium"
        ><HighlightText :text="hit.title" :terms="highlights"
      /></span>
      <Badge v-for="m in hit.matches" :key="m.source" variant="secondary">{{
        sourceLabel[m.source]
      }}</Badge>
    </span>
    <span
      v-if="methods.length || hit.kind !== 'book'"
      class="truncate text-xs font-normal text-muted-foreground"
    >
      <template v-for="method in methods" :key="method"
        >{{ method === "pinyin" ? "拼音匹配" : "模糊匹配"
        }}{{ hit.kind !== "book" ? " · " : "" }}</template
      >
      <HighlightText
        v-if="hit.kind !== 'book'"
        :text="[hit.bookName, ...(hit.path ?? [])].join(' / ')"
        :terms="highlights"
    /></span>
    <template v-for="m in hit.matches" :key="m.source">
      <span
        v-if="m.field === 'body' || m.title !== hit.title"
        :class="compact ? 'truncate' : 'line-clamp-2 wrap-anywhere'"
        class="text-sm font-normal whitespace-normal text-muted-foreground"
      >
        <template v-if="hit.matches.length > 1"
          >{{ sourceLabel[m.source] }} · </template
        ><template v-if="m.line">第 {{ m.line }} 行 · </template
        ><HighlightText
          :text="
            m.title !== hit.title && m.field === 'body'
              ? m.title + '  ' + m.snippet
              : m.snippet
          "
          :terms="[...terms, ...(m.highlights ?? [])]"
        />
      </span>
    </template>
  </span>
</template>
