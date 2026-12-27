<script setup lang="ts">
import { computed, ref } from "vue";
import { Plus, Trash2, Folder, CheckCircle, X } from "@lucide/vue";
import { Button } from "@/components/ui/button";
import { Field, FieldLabel, FieldDescription } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { SelectItem } from "@/components/ui/select";
import { Separator } from "@/components/ui/separator";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import TreeSelect from "@/components/TreeSelect.vue";
import IconButton from "@/components/IconButton.vue";
import OptionSelect from "@/components/OptionSelect.vue";
import { useSpaces } from "@/spaces/context";
import { key, target, locationName, choices, route } from "./routing";
import type { Connection, Overview, Target } from "./types";
const props = defineProps<{ data: Overview; test?: boolean }>();
const draft = defineModel<Connection>({ required: true });
const locations = computed(() => choices(props.data, draft.value));
const targets = computed(() =>
  locations.value.map((t) => ({ value: key(t), label: locationName(t) })),
);
const { user } = useSpaces();
const project = ref("");
const title = ref("");
const explicit = ref<Target>();
const preview = ref(false);
const result = computed(() =>
  route(props.data, draft.value, project.value, {
    title: title.value,
    explicit: explicit.value,
  }),
);
function specify(value?: string) {
  preview.value = false;
  explicit.value = value ? select(value) : undefined;
}
function select(value: string) {
  return target(locations.value.find((t) => key(t) === value));
}
function add() {
  draft.value.rules.push({
    project: "",
    target: target(draft.value.destination),
    templateId: "",
  });
}
</script>
<template>
  <div class="grid min-w-0 gap-5" v-if="draft.permissions.includes('create')">
    <div class="grid min-w-0 gap-4 sm:grid-cols-2">
      <Field
        ><FieldLabel>默认写入位置</FieldLabel>
        <TreeSelect
          aria-label="默认写入位置"
          class="w-full"
          :model-value="key(draft.destination)"
          :options="targets"
          placeholder="请选择可写目录"
          @update:model-value="draft.destination = select($event)"
        />
      </Field>
      <Field
        ><FieldLabel>默认模板</FieldLabel>
        <OptionSelect
          aria-label="默认模板"
          :model-value="draft.templateId"
          @update:model-value="draft.templateId = String($event)"
        >
          <SelectItem v-for="t in data.templates" :key="t.id" :value="t.id">{{
            t.name
          }}</SelectItem>
        </OptionSelect>
      </Field>
    </div>
    <Field orientation="horizontal" class="justify-between"
      ><div class="grid gap-2">
        <FieldLabel for="connector-smart">智能分类</FieldLabel
        ><FieldDescription
          >在授权范围内，根据文章主题选择合适的目录。</FieldDescription
        >
      </div>
      <Switch id="connector-smart" v-model="draft.smart"
    /></Field>
    <Separator />
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h3 class="font-medium">项目映射</h3>
      <Button
        variant="outline"
        size="sm"
        :disabled="draft.rules.length >= 100 || !targets.length"
        @click="add"
        ><Plus />添加映射</Button
      >
    </div>
    <FieldDescription v-if="!draft.rules.length"
      >可指定项目的写入位置和模板。没有匹配时使用默认设置。</FieldDescription
    >
    <div
      v-for="(r, i) in draft.rules"
      :key="i"
      class="grid min-w-0 items-center gap-2 sm:grid-cols-[1fr_1.6fr_1fr_auto]"
    >
      <div class="flex min-w-0 items-center gap-2">
        <Folder class="size-4 shrink-0" /><Input
          v-model="r.project"
          maxlength="64"
          :aria-label="'项目标识 ' + (i + 1)"
          placeholder="项目标识"
        />
      </div>
      <TreeSelect
        class="w-full"
        :aria-label="'项目保存位置 ' + (i + 1)"
        :options="targets"
        :model-value="key(r.target)"
        placeholder="重新选择位置"
        @update:model-value="r.target = select($event)"
      />
      <OptionSelect
        :aria-label="'项目模板 ' + (i + 1)"
        :model-value="r.templateId || 'default'"
        @update:model-value="
          r.templateId = $event === 'default' ? '' : String($event)
        "
      >
        <SelectItem value="default">跟随默认模板</SelectItem
        ><SelectItem v-for="t in data.templates" :key="t.id" :value="t.id">{{
          t.name
        }}</SelectItem></OptionSelect
      >
      <IconButton
        :label="'删除映射 ' + (r.project || i + 1)"
        @click="draft.rules.splice(i, 1)"
        ><Trash2
      /></IconButton>
    </div>
    <template v-if="test">
      <Separator />
      <h3 class="font-medium">试算保存位置</h3>
      <div class="grid min-w-0 gap-4 sm:grid-cols-2">
        <Field
          ><FieldLabel for="connector-test">项目标识（可选）</FieldLabel>
          <Input
            id="connector-test"
            v-model="project"
            maxlength="64"
            placeholder="项目标识，例如 yechuan"
            @update:model-value="preview = false"
            @keydown.enter="!$event.isComposing && (preview = true)"
          />
        </Field>
        <Field
          ><FieldLabel for="connector-title">文章标题（可选）</FieldLabel>
          <Input
            id="connector-title"
            v-model="title"
            maxlength="255"
            placeholder="例如 MySQL 迁移检查清单"
            @update:model-value="preview = false"
            @keydown.enter="!$event.isComposing && (preview = true)"
          />
        </Field>
      </div>
      <Field>
        <FieldLabel>指定位置（可选）</FieldLabel>
        <div class="flex gap-2">
          <TreeSelect
            aria-label="试算指定位置"
            class="min-w-0 flex-1"
            :model-value="explicit ? key(explicit) : ''"
            :options="targets"
            :placeholder="
              explicit ? '指定位置已失效，请重新选择' : '按写作规则选择位置'
            "
            @update:model-value="specify"
          />
          <IconButton v-if="explicit" label="清空指定位置" @click="specify()"
            ><X
          /></IconButton>
          <Button variant="outline" @click="preview = true">试算</Button>
        </div>
        <FieldDescription
          >仅预览当前规则，不调用模型，不创建文档。</FieldDescription
        ></Field
      >
      <Alert v-if="preview">
        <CheckCircle v-if="result.location" />
        <AlertTitle>{{ result.source }}</AlertTitle>
        <AlertDescription v-if="result.location">
          <p v-if="result.needsClassification">
            需要助手判断主题，以下为默认位置。
          </p>
          <p>
            {{ locationName(result.location) }} ·
            {{ result.template?.name }}
          </p>
          <p>
            {{
              result.location.spaceId === user.id
                ? "个人空间草稿"
                : "团队草稿，其他编辑成员可见"
            }}
          </p>
        </AlertDescription>
        <AlertDescription v-else
          >请重新选择可写位置或调整对应规则。不会自动转存到其他目录。</AlertDescription
        >
      </Alert>
    </template>
  </div>
  <FieldDescription v-else
    >此连接未获创建草稿权限，无需配置写作偏好。</FieldDescription
  >
</template>
