<script setup lang="ts">
import { computed } from "vue";
import { Badge } from "@/components/ui/badge";
import { FieldDescription } from "@/components/ui/field";
import { Separator } from "@/components/ui/separator";
import { changeParts, type Candidate, type Replacement } from "./replace";

const props = defineProps<{ item: Candidate; rule: Replacement }>();
const changes = computed(() =>
  (props.item.changes ?? []).map((line) => ({
    ...line,
    rows: [
      changeParts(line, props.rule, false),
      changeParts(line, props.rule, true),
    ],
  })),
);
</script>
<template>
  <section class="grid min-w-0 content-start gap-3" aria-label="文档差异">
    <header class="flex flex-wrap items-center gap-2">
      <h3 class="min-w-0 wrap-anywhere font-medium">{{ item.title }}</h3>
      <Badge variant="outline">v{{ item.version }}</Badge>
      <span class="text-sm text-muted-foreground">{{ item.count }} 处</span>
    </header>
    <FieldDescription v-if="item.blocked">
      {{ item.blocked }}
    </FieldDescription>
    <template v-for="line in changes" :key="line.field + line.line">
      <Separator />
      <span class="text-sm font-medium">{{
        line.field === "title" ? "标题" : "正文 · 第 " + line.line + " 行"
      }}</span>
      <div
        v-for="(parts, index) in line.rows"
        :key="index"
        class="flex min-w-0 items-start gap-3"
      >
        <Badge :variant="index ? 'secondary' : 'outline'">{{
          index ? "替换后" : "原文"
        }}</Badge>
        <div
          class="min-w-0 whitespace-pre-wrap wrap-anywhere font-mono text-sm"
        >
          <template v-for="(part, i) in parts" :key="i"
            ><template v-if="i % 2 === 0">{{ part }}</template
            ><ins v-else-if="index" class="bg-primary/15 text-inherit">{{
              part
            }}</ins
            ><del v-else class="bg-destructive/10 text-inherit">{{
              part
            }}</del></template
          ><span v-if="index && !line.after" class="text-muted-foreground"
            >（空）</span
          >
        </div>
      </div>
    </template>
  </section>
</template>
