<script setup lang="ts">
import { computed, useId } from "vue";
import { MousePointer2 } from "@lucide/vue";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Field,
  FieldLabel,
  FieldDescription,
  FieldError,
} from "@/components/ui/field";
import { Separator } from "@/components/ui/separator";
import { useSpaces } from "@/spaces/context";
import {
  actionNames,
  type AssistAction,
  type Availability,
  type EditorTarget,
} from "./types";
import {
  drafting,
  formatting,
  scopeNames,
  scopeChoices,
  serviceReasons,
  styleNames,
  translating,
  templateNames,
  type AssistantFieldError,
  type Prompt,
} from "./model";
import ChoiceField from "./ChoiceField.vue";
import ReferencePicker from "./ReferencePicker.vue";

const props = defineProps<{
  bookId: string;
  nodeId: string;
  status: Availability;
  target: EditorTarget;
  drawer: boolean;
  issue?: AssistantFieldError;
}>();
const form = defineModel<Prompt>({ required: true });
const emit = defineEmits<{
  choose: [action: AssistAction];
  capture: [];
  reload: [];
}>();
const { current, user } = useSpaces();
const id = useId();
const topicError = computed(() =>
  props.issue?.field === "topic" ? props.issue.message : "",
);
const instructionError = computed(() =>
  props.issue?.field === "instruction" ? props.issue.message : "",
);
const actions = computed(() =>
  (Object.keys(actionNames) as AssistAction[]).filter(
    (k) =>
      props.status.actions.includes(k) &&
      (props.status.service.enabled || k === "normalize"),
  ),
);
const scopes = computed(() => scopeChoices(form.value.action, props.target));
const styles = computed(() =>
  props.status.styles.flatMap((style) =>
    style === "custom" ? ["translate", style] : [style],
  ),
);
const source = computed(() => {
  const scope = form.value.scope;
  if (scope === "selection" || scope === "section") return props.target[scope];
  if (scope === "document") return { start: 0, end: props.target.body.length };
  return undefined;
});
const descriptions: Partial<Record<AssistAction, string>> = {
  normalize: "在本地整理标题、列表和长段落，识别到的凭据会替换为 *****。",
  format:
    "调整标题、段落和列表，保持原文顺序。发送前会将识别到的凭据替换为 *****。请选择完整行。",
  continue: "在记录的光标处续写，使用选区时从选区末尾开始。",
  summary: "可将摘要单独放在正文开头。",
  titles: "生成三个备选标题，只更新文档标题。",
};
</script>
<template>
  <div class="@container grid min-w-0 grid-cols-1 gap-5">
    <div v-if="!status.service.enabled" class="grid gap-2">
      <p class="text-sm text-muted-foreground">
        {{
          serviceReasons[status.service.reason ?? ""] ?? "模型暂不可用"
        }}。仍可使用本地整理。
      </p>
      <div class="flex flex-wrap gap-2">
        <Button
          v-if="user.admin && status.service.reason === 'ai_disabled'"
          variant="outline"
          size="sm"
          as-child
          ><a href="#admin/ai">AI 服务策略</a></Button
        >
        <Button
          v-else-if="current.role === 'owner'"
          variant="outline"
          size="sm"
          as-child
          ><a href="#space/ai">模型设置</a></Button
        >
        <Button type="button" variant="ghost" size="sm" @click="emit('reload')"
          >刷新状态</Button
        >
      </div>
    </div>
    <ChoiceField
      :model-value="form.action"
      label="写作操作"
      :values="actions"
      :names="actionNames"
      @update:model-value="emit('choose', $event)"
    >
      <FieldDescription v-if="descriptions[form.action]">{{
        descriptions[form.action]
      }}</FieldDescription>
    </ChoiceField>
    <template v-if="drafting(form.action)">
      <Field :data-invalid="!!topicError">
        <FieldLabel :for="id + 'topic'">写作主题</FieldLabel>
        <Input
          :id="id + 'topic'"
          v-model="form.topic"
          required
          :aria-invalid="!!topicError"
          :aria-describedby="topicError ? id + 'topic-error' : undefined"
          :maxlength="status.limits.topic"
          placeholder="例如，新成员如何加入团队"
        />
        <FieldError v-if="topicError" :id="id + 'topic-error'">{{
          topicError
        }}</FieldError>
      </Field>
      <ChoiceField
        v-model="form.template"
        label="文章模板"
        :values="status.templates"
        :names="templateNames"
      />
    </template>
    <ChoiceField
      v-if="form.action === 'rewrite'"
      v-model="form.style"
      label="改写方式"
      :values="styles"
      :names="styleNames"
    >
      <FieldDescription v-if="translating(form)">
        仅翻译正文文字，代码、表格和链接保持原样。替换前会检查 Markdown 结构。
      </FieldDescription>
    </ChoiceField>
    <ChoiceField
      v-if="form.action === 'summary'"
      v-model="form.style"
      label="摘要形式"
      :values="['paragraph', 'bullets']"
      :names="{ paragraph: '短导语', bullets: '要点列表' }"
    />
    <div class="grid min-w-0 grid-cols-1 gap-2">
      <ChoiceField
        v-if="scopes.length"
        v-model="form.scope"
        label="原文范围"
        placeholder="请选择允许使用的原文"
        :values="scopes"
        :names="scopeNames"
      >
        <FieldDescription v-if="form.scope === 'auto'"
          >从最近的标题到光标，最多
          {{ status.limits.continueChars }}
          字。发送前可核对实际内容。</FieldDescription
        >
        <FieldDescription
          v-else-if="source"
          class="whitespace-pre-wrap wrap-anywhere"
          >{{
            target.body.slice(
              source.start,
              Math.min(source.end, source.start + 120),
            )
          }}{{ source.end - source.start > 120 ? "…" : "" }}</FieldDescription
        >
      </ChoiceField>
      <FieldDescription v-else
        >正文为空，请先输入内容或选择起草。</FieldDescription
      >
      <Field
        v-if="drafting(form.action) && target.body"
        orientation="horizontal"
      >
        <Checkbox v-model="form.includeCursor" :id="id + 'cursor'" /><FieldLabel
          :for="id + 'cursor'"
          >保留光标位置以便插入</FieldLabel
        >
      </Field>
      <Button
        size="sm"
        type="button"
        variant="outline"
        class="justify-self-start"
        @click="emit('capture')"
        ><MousePointer2 />重新获取选区和光标</Button
      >
      <FieldDescription v-if="drawer"
        >需要重新选段时，先收起面板回到编辑器。</FieldDescription
      >
    </div>
    <template v-if="form.action !== 'normalize'">
      <Field v-if="form.previous">
        <FieldLabel :for="id + 'previous'">上次建议</FieldLabel>
        <Textarea
          :id="id + 'previous'"
          v-model="form.previous"
          class="max-h-52"
        />
      </Field>
      <Field :data-invalid="!!instructionError">
        <FieldLabel :for="id + 'prompt'">{{
          form.previous
            ? "继续修改"
            : form.style === "translate"
              ? "目标语言与翻译要求"
              : "写作要求"
        }}</FieldLabel>
        <Textarea
          :id="id + 'prompt'"
          v-model="form.instruction"
          :aria-invalid="!!instructionError"
          :aria-describedby="instructionError ? id + 'prompt-error' : undefined"
          :maxlength="status.limits.instruction"
          :placeholder="
            form.style === 'translate'
              ? '例如，译成英文，保留产品名称'
              : form.action === 'format'
                ? '例如，将操作流程排成有序步骤'
                : '例如，面向新同事，保留所有专有名词'
          "
        />
        <FieldError v-if="instructionError" :id="id + 'prompt-error'">{{
          instructionError
        }}</FieldError>
      </Field>
      <template v-if="!formatting(form.action)">
        <Field>
          <FieldLabel :for="id + 'notes'">补充材料或提纲</FieldLabel>
          <Textarea
            :id="id + 'notes'"
            v-model="form.notes"
            placeholder="可选，粘贴要点、事实或编辑提纲"
            class="max-h-72"
          />
        </Field>
        <Separator />
        <ReferencePicker
          v-model="form.references"
          :book-id="bookId"
          :node-id="nodeId"
        />
      </template>
    </template>
  </div>
</template>
