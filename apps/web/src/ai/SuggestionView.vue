<script setup lang="ts">
import { computed, ref, useId } from "vue";
import { Copy, ListTree, PencilLine } from "@lucide/vue";
import IconButton from "@/components/IconButton.vue";
import MarkdownBody from "@/components/MarkdownBody.vue";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
  FieldTitle,
} from "@/components/ui/field";
import { Separator } from "@/components/ui/separator";
import { Tabs, TabsList, TabsTrigger, TabsContent } from "@/components/ui/tabs";
import { toast } from "@/lib/feedback";
import ChoiceField from "./ChoiceField.vue";
import {
  modeNames,
  destinations,
  formatting,
  type Choice,
  type AssistantFieldError,
} from "./model";
import { renderDraftPreview } from "./diff";
import { actionNames, type Suggestion } from "./types";
const props = defineProps<{ item: Suggestion; issue?: AssistantFieldError }>();
const choice = defineModel<Choice>({ required: true });
const emit = defineEmits<{ revise: [outline: boolean] }>();
const id = useId();
const selectedError = computed(() =>
  props.issue?.field === "selected" ? props.issue.message : "",
);
const overwriteError = computed(() =>
  props.issue?.field === "overwrite" ? props.issue.message : "",
);
const candidate = computed(() => props.item.result.candidate);
const action = computed(() => props.item.input.action);
const modes = computed(() => destinations(props.item));
const canPreview = computed(
  () =>
    !!candidate.value.body &&
    candidate.value.body.length <= 65536 &&
    candidate.value.body.split("\n", 2001).length <= 2000,
);
const rendered = computed(() =>
  renderDraftPreview(candidate.value.body ?? "", id),
);
const tab = ref("preview");
function select(index: number, add: boolean) {
  choice.value.selected = add
    ? [...choice.value.selected, index]
    : choice.value.selected.filter((v) => v !== index);
}
async function copy(value: string) {
  try {
    await navigator.clipboard.writeText(value);
    toast.success("内容已复制");
  } catch {
    toast.error("复制失败，请手动选择文字。");
  }
}
</script>
<template>
  <div class="grid min-w-0 grid-cols-1 gap-4 text-sm wrap-anywhere">
    <FieldDescription
      >{{ actionNames[action] }} · 基于草稿 v{{ item.original.version }} ·
      {{
        item.preview.local ? "本地处理" : item.preview.service.model
      }}</FieldDescription
    >
    <FieldDescription v-if="item.result.redactionCount"
      >正文已脱敏 {{ item.result.redactionCount }} 处，请核对标为
      <code>*****</code> 的内容。</FieldDescription
    >
    <div v-for="(title, i) in candidate.titles" :key="i" class="grid gap-1">
      <div class="flex items-start gap-1">
        <p class="min-w-0 flex-1 font-medium">{{ title }}</p>
        <IconButton label="复制标题" @click="copy(title)"><Copy /></IconButton>
      </div>
      <Button
        type="button"
        size="sm"
        :variant="choice.titleIndex === i ? 'secondary' : 'outline'"
        :aria-pressed="choice.titleIndex === i"
        class="justify-self-start"
        @click="choice.titleIndex = i"
        >{{ choice.titleIndex === i ? "已选标题" : "选择标题" }}
        {{ i + 1 }}</Button
      >
    </div>
    <div v-if="candidate.title" class="grid gap-1">
      <div class="flex items-center justify-between">
        <FieldTitle>标题建议</FieldTitle>
        <IconButton label="复制标题" @click="copy(candidate.title)"
          ><Copy
        /></IconButton>
      </div>
      <p class="text-base font-semibold">{{ candidate.title }}</p>
    </div>
    <div v-if="candidate.summary" class="grid gap-1">
      <div class="flex items-center justify-between">
        <FieldTitle>{{ action === "summary" ? "摘要" : "导语" }}</FieldTitle>
        <IconButton label="复制摘要" @click="copy(candidate.summary)"
          ><Copy
        /></IconButton>
      </div>
      <p class="whitespace-pre-wrap">{{ candidate.summary }}</p>
    </div>
    <template v-if="candidate.body">
      <Tabs v-model="tab" class="min-w-0">
        <div
          class="sticky top-0 z-1 flex items-center justify-between bg-background py-1"
        >
          <TabsList v-if="canPreview" aria-label="建议稿展示">
            <TabsTrigger value="preview">预览</TabsTrigger>
            <TabsTrigger value="source">源码</TabsTrigger>
          </TabsList>
          <FieldTitle v-else>建议稿源码</FieldTitle>
          <IconButton label="复制 Markdown" @click="copy(candidate.body)"
            ><Copy
          /></IconButton>
        </div>
        <template v-if="canPreview">
          <TabsContent value="preview">
            <article
              class="prose prose-neutral dark:prose-invert mx-auto min-w-0 max-w-3xl wrap-anywhere"
            >
              <MarkdownBody :content="rendered" :allow-copy="false" />
            </article>
          </TabsContent>
          <TabsContent value="source"
            ><p class="font-mono whitespace-pre-wrap">
              {{ candidate.body }}
            </p></TabsContent
          >
        </template>
        <p v-else class="font-mono whitespace-pre-wrap">{{ candidate.body }}</p>
      </Tabs>
    </template>
    <div v-if="!formatting(action)" class="flex flex-wrap gap-2">
      <Button
        v-if="action === 'outline'"
        variant="outline"
        size="sm"
        type="button"
        @click="emit('revise', true)"
        ><ListTree />按提纲写全文</Button
      >
      <Button
        variant="outline"
        size="sm"
        type="button"
        @click="emit('revise', false)"
        ><PencilLine />继续修改</Button
      >
    </div>
    <Separator />
    <ChoiceField
      v-if="modes.length > 1"
      v-model="choice.mode"
      label="采纳方式"
      :values="modes"
      :names="
        item.original.body
          ? modeNames
          : { ...modeNames, replaceAll: '写入空白正文' }
      "
    />
    <FieldTitle v-else>{{ modeNames[choice.mode] }}</FieldTitle>
    <template
      v-if="
        action === 'generate' && !['title', 'prepend'].includes(choice.mode)
      "
    >
      <Field orientation="horizontal"
        ><Checkbox :id="id + 'title'" v-model="choice.useTitle" /><FieldLabel
          :for="id + 'title'"
          >同时采用标题</FieldLabel
        ></Field
      >
      <Field orientation="horizontal"
        ><Checkbox
          :id="id + 'summary'"
          v-model="choice.useSummary"
        /><FieldLabel :for="id + 'summary'"
          >将导语放在建议稿开头</FieldLabel
        ></Field
      >
    </template>
    <Field
      v-if="choice.mode === 'replace' && item.result.changes?.length"
      :data-invalid="!!selectedError"
    >
      <FieldTitle>选择要采纳的段落</FieldTitle>
      <FieldError v-if="selectedError" :id="id + 'selected-error'">{{
        selectedError
      }}</FieldError>
      <div
        v-for="(change, i) in item.result.changes"
        :key="change.index"
        class="grid min-w-0 gap-1.5"
      >
        <Field orientation="horizontal">
          <Checkbox
            :id="id + 'part' + i"
            :model-value="choice.selected.includes(change.index)"
            :aria-invalid="!!selectedError"
            :aria-describedby="
              selectedError ? id + 'selected-error' : undefined
            "
            @update:model-value="select(change.index, $event === true)"
          />
          <FieldLabel :for="id + 'part' + i">改写 {{ i + 1 }}</FieldLabel>
        </Field>
        <p class="whitespace-pre-wrap text-muted-foreground">
          原文 · {{ change.before }}
        </p>
        <p class="whitespace-pre-wrap">建议 · {{ change.after }}</p>
      </div>
    </Field>
    <Field
      v-if="choice.mode === 'replaceAll' && item.original.body"
      :data-invalid="!!overwriteError"
    >
      <Field orientation="horizontal">
        <Checkbox
          :id="id + 'overwrite'"
          v-model="choice.overwrite"
          :aria-invalid="!!overwriteError"
          :aria-describedby="
            overwriteError ? id + 'overwrite-error' : undefined
          "
        />
        <FieldLabel :for="id + 'overwrite'"
          >我确认要替换现有全部正文，将在下一步核对差异</FieldLabel
        >
      </Field>
      <FieldError v-if="overwriteError" :id="id + 'overwrite-error'">{{
        overwriteError
      }}</FieldError>
    </Field>
  </div>
</template>
