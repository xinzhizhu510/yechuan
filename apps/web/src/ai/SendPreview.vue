<script setup lang="ts">
import { computed } from "vue";
import { ShieldCheck, Server } from "@lucide/vue";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { FieldTitle, FieldDescription } from "@/components/ui/field";
import { Separator } from "@/components/ui/separator";
import { Tabs, TabsList, TabsTrigger, TabsContent } from "@/components/ui/tabs";
import {
  actionNames,
  type AssistInput,
  type Draft,
  type Preview,
  type ReferenceSource,
} from "./types";
import { scopeNames } from "./model";

const props = defineProps<{
  preview: Preview;
  input: AssistInput;
  original: Draft;
  references: ReferenceSource[];
}>();
const range = computed(() => props.preview.range);
const labels: Record<string, string> = {
  topic: "主题",
  source: "原文",
  instruction: "写作要求",
  notes: "补充材料",
  previous: "上次建议",
  references: "参考文档",
};
// 只解析服务端返回的脱敏预览。不能把原文或真实链接补回将要外发的内容。
const materials = computed(() => {
  try {
    const data = JSON.parse(props.preview.prompt);
    return Object.entries(data).flatMap(([key, value]) =>
      (Array.isArray(value) ? value : [value]).map((part, i) => ({
        name:
          (labels[key] ?? key) + (Array.isArray(value) ? " " + (i + 1) : ""),
        text: typeof part === "string" ? part : JSON.stringify(part),
      })),
    );
  } catch {
    return [];
  }
});
const localText = computed(() =>
  props.preview.redactionCount
    ? (props.preview.redactedSource ?? "〔已隐藏敏感内容〕")
    : range.value
      ? props.original.body.slice(range.value.start, range.value.end)
      : "",
);
</script>
<template>
  <section class="grid min-w-0 grid-cols-1 gap-4 text-sm wrap-anywhere">
    <div class="grid gap-1.5">
      <FieldTitle
        ><ShieldCheck v-if="preview.local" class="size-4 text-primary" /><Server
          v-else
          class="size-4 text-primary"
        />{{
          preview.local ? "页川本地处理" : preview.service.host
        }}</FieldTitle
      >
      <p v-if="!preview.local">{{ preview.service.model }}</p>
      <FieldDescription
        >{{ actionNames[input.action] }} · 草稿 v{{ original.version }} ·
        {{ preview.sourceBytes.toLocaleString() }} 字节</FieldDescription
      >
      <p>
        原文范围 · {{ scopeNames[input.scope ?? "auto"]
        }}<span v-if="range"
          >（第 {{ range.start + 1 }} 至 {{ range.end }} 位）</span
        >
      </p>
      <p v-for="entry in references" :key="entry.nodeId">
        引用 · {{ entry.title }} ·
        {{ entry.source === "draft" ? "草稿" : "发布版" }} v{{
          entry.version
        }}
        · {{ entry.range ? "选段" : "全文" }}
      </p>
    </div>
    <Alert v-if="preview.redactionCount || preview.instructionRedactionCount">
      <ShieldCheck />
      <AlertTitle>已自动脱敏</AlertTitle>
      <AlertDescription>
        <p v-if="preview.redactionCount">
          正文中 {{ preview.redactionCount }} 处凭据已替换为
          <code>*****</code>，采纳后才会写入草稿。
        </p>
        <p v-if="preview.instructionRedactionCount">
          排版要求中
          {{ preview.instructionRedactionCount }} 处凭据已隐藏，仅影响本次请求。
        </p>
      </AlertDescription>
    </Alert>
    <Separator />
    <template v-if="preview.local">
      <p>本次由页川本地处理，不调用外部模型，也不消耗额度。</p>
      <FieldTitle>{{
        preview.redactionCount ? "待整理内容（已脱敏）" : "待整理原文"
      }}</FieldTitle>
      <p class="font-mono whitespace-pre-wrap">{{ localText }}</p>
    </template>
    <template v-else>
      <p>
        请检查下方实际发送的内容，确认不含私密信息。确认后会调用一次模型，取消或失败也可能计费。
      </p>
      <Tabs
        :default-value="materials.length ? 'materials' : 'raw'"
        class="min-w-0 gap-4"
      >
        <div class="sticky top-0 z-1 bg-background py-1">
          <TabsList aria-label="模型输入">
            <TabsTrigger v-if="materials.length" value="materials"
              >发送材料</TabsTrigger
            >
            <TabsTrigger value="raw">原始消息</TabsTrigger>
          </TabsList>
        </div>
        <TabsContent value="materials" class="grid min-w-0 grid-cols-1 gap-4">
          <div
            v-for="part in materials"
            :key="part.name"
            class="grid min-w-0 gap-2"
          >
            <FieldTitle>{{ part.name }}</FieldTitle>
            <p class="whitespace-pre-wrap">{{ part.text }}</p>
          </div>
        </TabsContent>
        <TabsContent value="raw"
          ><p class="font-mono whitespace-pre-wrap">
            {{ preview.prompt }}
          </p></TabsContent
        >
      </Tabs>
      <div class="grid min-w-0 gap-2">
        <FieldTitle>系统指令</FieldTitle>
        <p class="whitespace-pre-wrap text-muted-foreground">
          {{ preview.system }}
        </p>
      </div>
    </template>
  </section>
</template>
