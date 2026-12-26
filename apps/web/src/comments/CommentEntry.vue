<script setup lang="ts">
import { computed } from "vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { Badge } from "@/components/ui/badge";
import type { Reply, Thread } from "./api";

const props = defineProps<{ item: Reply | Thread; compact?: boolean }>();
const thread = computed(() => ("scope" in props.item ? props.item : undefined));
function date(iso: string) {
  return new Date(iso).toLocaleString("zh-CN", {
    dateStyle: "short",
    timeStyle: "short",
    hour12: false,
  });
}
</script>
<template>
  <article class="grid min-w-0 gap-2 text-sm wrap-anywhere">
    <div v-if="thread" class="flex flex-wrap items-center gap-1.5">
      <Badge variant="outline"
        >{{ thread.scope === "internal" ? "内部" : "发布版" }} · v{{
          thread.documentVersion
        }}</Badge
      >
      <StatusBadge :tone="thread.state === 'resolved' ? 'success' : 'info'">{{
        thread.state === "resolved" ? "已解决" : "讨论中"
      }}</StatusBadge>
    </div>
    <header
      class="flex flex-wrap items-baseline justify-between gap-x-2 gap-y-1"
    >
      <span class="min-w-0 truncate font-medium" :title="item.authorName">{{
        item.authorName
      }}</span>
      <time class="text-xs text-muted-foreground" :datetime="item.createdAt">{{
        date(item.createdAt)
      }}</time>
    </header>
    <blockquote
      v-if="thread?.anchor"
      class="border-l-2 pl-2 whitespace-pre-wrap text-muted-foreground"
      :class="{ 'line-clamp-2': compact }"
    >
      {{ thread.anchor.quote }}
    </blockquote>
    <p class="whitespace-pre-wrap" :class="{ 'line-clamp-4': compact }">
      {{ item.content }}
    </p>
    <p
      v-if="thread?.resolvedAt && !compact"
      class="text-xs text-muted-foreground"
    >
      {{ thread.resolvedByName }} 于
      <time :datetime="thread.resolvedAt">{{ date(thread.resolvedAt) }}</time>
      解决了讨论
    </p>
    <div
      v-if="$slots.default"
      class="flex min-w-0 flex-wrap items-center gap-2"
    >
      <slot />
    </div>
  </article>
</template>
