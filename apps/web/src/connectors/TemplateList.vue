<script setup lang="ts">
import { computed, ref, useTemplateRef, useId } from "vue";
import { Plus, Copy, ArrowUp, ArrowDown, Trash2 } from "@lucide/vue";
import { toast } from "@/lib/feedback";
import { focusInvalid } from "@/team/team";
import { Button } from "@/components/ui/button";
import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
} from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { SelectItem } from "@/components/ui/select";
import { Separator } from "@/components/ui/separator";
import {
  Dialog,
  DialogTitle,
  DialogDescription,
  DialogHeader,
  DialogFooter,
} from "@/components/ui/dialog";
import OptionSelect from "@/components/OptionSelect.vue";
import IconButton from "@/components/IconButton.vue";
import DialogLayout from "@/components/DialogLayout.vue";
import DialogBody from "@/components/DialogBody.vue";
import FormError from "@/components/FormError.vue";
import MarkdownBody from "@/components/MarkdownBody.vue";
import AdminFormLayout from "@/components/AdminFormLayout.vue";
import { renderDraftPreview } from "@/ai/diff";
import { useChange } from "./changes";
import Prompt from "./Prompt.vue";
import type { Template, Overview } from "./types";
const props = defineProps<{ data: Overview; stale: boolean }>();
const emit = defineEmits<{ refresh: [] }>();
const { change, busy, review } = useChange(() => emit("refresh"));
const prompt = useTemplateRef("prompt");
const open = ref(false);
const draft = ref<Template>({ id: "", name: "", description: "", body: "" });
const baseline = ref("");
const tried = ref(false);
const useFor = ref("");
const isBuiltin = (id: string) => !!id && id.length !== 32;
const builtin = computed(() => isBuiltin(draft.value.id));
const groups = computed(() => [
  {
    title: "内置模板",
    items: props.data.templates.filter((t) => isBuiltin(t.id)),
  },
  {
    title: "我的模板",
    items: props.data.templates.filter((t) => !isBuiltin(t.id)),
  },
]);
const eligible = computed(() =>
  props.data.connections.filter(
    (c) =>
      c.permissions.includes("create") &&
      ["active", "pending"].includes(c.status),
  ),
);
function affected(id: string) {
  return id
    ? props.data.connections.filter(
        (c) => c.templateId === id || c.rules.some((r) => r.templateId === id),
      )
    : [];
}
const scope = useId();
// 章节选项写入可读的生成说明，只在排版预览中略去这些指令。
const instruction = /^> 章节要求：(必填|无材料时省略)\n?/gm;
const preview = computed(() =>
  renderDraftPreview(draft.value.body.replace(instruction, ""), scope),
);
const nameError = computed(() =>
  !draft.value.name.trim()
    ? "请填写模板名称。"
    : props.data.templates.some(
          (t) =>
            t.id !== draft.value.id &&
            t.name.toLowerCase() === draft.value.name.trim().toLowerCase(),
        )
      ? "名称已存在，请更换。"
      : "",
);
const bodyError = computed(() =>
  !draft.value.body.trim()
    ? "请填写模板正文。"
    : draft.value.body.length > 16384
      ? "正文长度不能超过 16384 个字符。"
      : "",
);
const changed = computed(() => baseline.value !== JSON.stringify(draft.value));
function edit(t?: Template, copy = false) {
  draft.value = t ? { ...t } : { id: "", name: "", description: "", body: "" };
  if (copy) {
    draft.value.id = "";
    draft.value.name = draft.value.name.slice(0, 56) + " 副本";
  }
  baseline.value = JSON.stringify(draft.value);
  tried.value = false;
  useFor.value = "";
  open.value = true;
  review.value = "";
}
async function close() {
  if (busy.value) return;
  if (
    changed.value &&
    (await prompt.value?.ask(
      "放弃修改？",
      "未保存的模板内容将丢失。",
      "放弃修改",
      true,
    )) !== "yes"
  )
    return;
  open.value = false;
}
async function save() {
  tried.value = true;
  if (nameError.value || bodyError.value) {
    focusInvalid("template-edit");
    return;
  }
  const items = affected(draft.value.id);
  if (
    items.length &&
    (await prompt.value?.ask(
      "保存模板修改？",
      "将影响 " + items.length + " 条连接以后生成的文章。已有文章不变。",
      "保存模板",
    )) !== "yes"
  )
    return;
  void change({ action: "saveTemplate", template: draft.value }, () => {
    open.value = false;
    toast.success("模板已保存");
  });
}
async function remove() {
  if (
    (await prompt.value?.ask(
      "删除「" + draft.value.name + "」？",
      "模板无法恢复，已保存的文章不会改变。",
      "删除模板",
      true,
    )) !== "yes"
  )
    return;
  void change({ action: "deleteTemplate", template: draft.value }, () => {
    open.value = false;
    toast.success("模板已删除");
  });
}
function assign() {
  const c = eligible.value.find((c) => c.id === useFor.value);
  if (!c) return;
  void change(
    { action: "update", connection: { ...c, templateId: draft.value.id } },
    () => {
      open.value = false;
      toast.success("默认模板已更新");
    },
  );
}
// 仅对以二级标题分隔的模板开放章节调整。含围栏代码或前置说明时，按原文直接编辑。
const blocks = computed(() => {
  const text = draft.value.body;
  if (!text.startsWith("## ") || /^`{3}|^~{3}/m.test(text)) return [];
  return text.split(/\n(?=## )/);
});
function move(i: number, step: number) {
  const next = [...blocks.value];
  const [section] = next.splice(i, 1);
  if (step) next.splice(i + step, 0, section);
  draft.value.body = next.join("\n");
}
function requirement(index: number, value: string) {
  const next = [...blocks.value];
  const lines = next[index].split("\n");
  if (/^> 章节要求：(必填|无材料时省略)$/.test(lines[1] || ""))
    lines.splice(1, 1);
  if (value !== "默认") lines.splice(1, 0, "> 章节要求：" + value);
  next[index] = lines.join("\n");
  draft.value.body = next.join("\n");
}
</script>
<template>
  <AdminFormLayout label="文档模板">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h2 class="font-medium">文档模板</h2>
      <Button :disabled="stale" @click="edit()"><Plus />新建模板</Button>
    </div>
    <section
      v-for="group in groups"
      :key="group.title"
      class="grid min-w-0 gap-4"
    >
      <h3 class="font-medium">{{ group.title }}</h3>
      <FieldDescription v-if="!group.items.length"
        >可以复制内置模板，再按自己的写作习惯调整。</FieldDescription
      >
      <template v-for="(item, i) in group.items" :key="item.id">
        <Separator v-if="i" />
        <div class="flex min-w-0 flex-wrap items-center justify-between gap-2">
          <div class="min-w-0 flex-1 wrap-anywhere text-sm">
            <p class="font-medium">{{ item.name }}</p>
            <FieldDescription
              >{{ item.description }} ·
              {{ affected(item.id).length }} 条连接使用</FieldDescription
            >
          </div>
          <div class="flex items-center gap-1">
            <Button variant="outline" size="sm" @click="edit(item)">{{
              isBuiltin(item.id) ? "预览" : "编辑"
            }}</Button>
            <IconButton
              :label="'复制模板 ' + item.name"
              @click="edit(item, true)"
              ><Copy
            /></IconButton>
          </div>
        </div>
      </template>
    </section>
  </AdminFormLayout>
  <Dialog :open="open" @update:open="!$event && close()">
    <DialogLayout
      id="template-edit"
      size="workspace"
      :show-close-button="!busy"
    >
      <DialogHeader
        ><DialogTitle>{{
          builtin ? "预览内置模板" : draft.id ? "编辑模板" : "新建模板"
        }}</DialogTitle
        ><DialogDescription
          >仅用于文章结构与生成说明，不会扩大助手权限。</DialogDescription
        ></DialogHeader
      >
      <DialogBody class="flex-1"
        ><div class="grid min-w-0 gap-6 p-1 md:grid-cols-2">
          <div class="grid min-w-0 content-start gap-4">
            <Field
              ><FieldLabel for="tmpl-name">模板名称</FieldLabel
              ><Input
                id="tmpl-name"
                v-model="draft.name"
                maxlength="64"
                :readonly="builtin"
                :aria-invalid="tried && !!nameError"
                aria-describedby="tmpl-name-error"
              /><FieldError v-if="tried && nameError" id="tmpl-name-error">{{
                nameError
              }}</FieldError></Field
            >
            <Field
              ><FieldLabel for="tmpl-desc">用途及生成说明</FieldLabel
              ><Textarea
                id="tmpl-desc"
                v-model="draft.description"
                maxlength="500"
                :readonly="builtin"
                placeholder="例如没有材料的章节可以省略"
            /></Field>
            <Field
              ><FieldLabel for="tmpl-body">Markdown 正文</FieldLabel
              ><Textarea
                id="tmpl-body"
                class="min-h-44 max-h-72 font-mono"
                v-model="draft.body"
                maxlength="16384"
                :readonly="builtin"
                :aria-invalid="tried && !!bodyError"
                aria-describedby="tmpl-body-error"
              /><FieldError v-if="tried && bodyError" id="tmpl-body-error">{{
                bodyError
              }}</FieldError></Field
            >
            <template v-if="!builtin">
              <Button
                size="sm"
                class="w-fit"
                variant="outline"
                @click="draft.body += (draft.body ? '\n\n' : '') + '## 新章节'"
                ><Plus />添加章节</Button
              >
              <div
                v-for="(s, i) in blocks"
                :key="i"
                class="flex min-w-0 items-center gap-1"
              >
                <span class="min-w-0 flex-1 truncate text-sm">{{
                  s.split("\n")[0].slice(3)
                }}</span>
                <OptionSelect
                  class="max-w-32"
                  :aria-label="'章节要求 ' + (i + 1)"
                  :model-value="
                    s
                      .split('\n')[1]
                      ?.match(/^> 章节要求：(必填|无材料时省略)$/)?.[1] ||
                    '默认'
                  "
                  @update:model-value="requirement(i, String($event))"
                >
                  <SelectItem
                    v-for="label in ['默认', '必填', '无材料时省略']"
                    :key="label"
                    :value="label"
                    >{{ label }}</SelectItem
                  >
                </OptionSelect>
                <IconButton label="上移章节" :disabled="!i" @click="move(i, -1)"
                  ><ArrowUp
                /></IconButton>
                <IconButton
                  label="下移章节"
                  :disabled="i === blocks.length - 1"
                  @click="move(i, 1)"
                  ><ArrowDown
                /></IconButton>
                <IconButton label="移除章节" @click="move(i, 0)"
                  ><Trash2
                /></IconButton>
              </div>
            </template>
          </div>
          <div class="grid min-w-0 content-start gap-4">
            <h3 class="font-medium">排版预览</h3>
            <article
              class="prose prose-neutral dark:prose-invert min-w-0 max-w-none wrap-anywhere"
            >
              <MarkdownBody :content="preview" :allow-copy="false" />
            </article>
            <template v-if="draft.id">
              <FieldDescription v-if="affected(draft.id).length"
                >正在使用　{{
                  affected(draft.id)
                    .map((c) => c.name)
                    .join("、")
                }}。删除前请先解除所有引用。</FieldDescription
              >
              <template v-if="eligible.length && !changed">
                <Separator />
                <OptionSelect
                  aria-label="选择适用连接"
                  placeholder="选择适用连接"
                  :model-value="useFor"
                  @update:model-value="useFor = String($event)"
                  ><SelectItem
                    v-for="c in eligible"
                    :key="c.id"
                    :value="c.id"
                    >{{ c.name }}</SelectItem
                  ></OptionSelect
                >
                <Button
                  variant="outline"
                  :disabled="busy || !!review || stale || !useFor"
                  @click="assign"
                  >用作默认模板</Button
                ></template
              >
            </template>
          </div>
        </div></DialogBody
      >
      <FormError kind="review" :message="review" />
      <DialogFooter class="flex-row flex-wrap">
        <Button variant="ghost" :disabled="busy" @click="close">关闭</Button>
        <Button
          v-if="!builtin && draft.id"
          variant="outline"
          :disabled="busy || !!review || stale || !!affected(draft.id).length"
          @click="remove"
          >删除模板</Button
        >
        <Button
          v-if="builtin"
          :disabled="busy || stale"
          @click="edit(draft, true)"
          >复制为我的模板</Button
        >
        <Button v-else :disabled="busy || !!review || stale" @click="save"
          >保存模板</Button
        >
      </DialogFooter>
    </DialogLayout></Dialog
  >
  <Prompt ref="prompt" />
</template>
