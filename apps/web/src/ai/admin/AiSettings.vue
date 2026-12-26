<script setup lang="ts">
import ActionLabel from "@/components/ActionLabel.vue";
import { computed } from "vue";
import { ChartNoAxesColumn, Plug, Trash2 } from "@lucide/vue";
import AdminFormLayout from "@/components/AdminFormLayout.vue";
import FormError from "@/components/FormError.vue";
import LoadError from "@/components/LoadError.vue";
import PageSkeleton from "@/components/PageSkeleton.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { Button } from "@/components/ui/button";
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldError,
  FieldLabel,
} from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Separator } from "@/components/ui/separator";
import { Switch } from "@/components/ui/switch";
import ActionDialog from "@/spaces/ActionDialog.vue";
import { go, useSpaces } from "@/spaces/context";
import { formId, useAiSettings } from "./useAiSettings";

const props = defineProps<{ platform?: boolean }>();
const { current: space, user } = useSpaces();
const {
  limits,
  saved,
  service,
  form,
  issues,
  requiredKey,
  dirty,
  probe,
  operation,
  confirm,
  blocked,
  stale,
  canProbe,
  busy,
  loadError,
  verification,
  load,
  request,
  execute,
} = useAiSettings(!!props.platform);
const scope = computed(() =>
  props.platform ? "全站" : space.value.personal ? "个人空间" : "团队",
);
const confirmation = computed(() => {
  if (operation.value === "probe")
    return {
      title: "测试模型连接？",
      confirm: "开始测试",
      description:
        "将使用已保存的模型 " +
        service.value?.model +
        "，向 " +
        service.value?.endpoint +
        " 发送一条固定测试消息，不含文档内容。会占用一次调用额度，可能产生费用。",
    };
  if (operation.value === "clear")
    return {
      title: "清除模型配置？",
      confirm: "清除配置",
      description:
        "将关闭" +
        scope.value +
        "的 AI 写作并删除服务地址、模型名和密钥。额度设置和调用记录保留，重新配置时需再次填写密钥。",
    };
  return {
    title: "确认保存" + scope.value + " AI 设置？",
    confirm: "确认保存",
    description: props.platform
      ? form.enabled
        ? "所有已启用模型的空间均可按各自的权限和额度调用外部服务。"
        : "所有空间将停止调用外部模型。普通编辑和本地整理不受影响。"
      : form.enabled
        ? "获准的编辑成员确认后，可以将选定材料发送至 " +
          form.endpoint.trim() +
          "，由 " +
          form.model.trim() +
          " 处理。请核对服务方的数据政策和计费方式。"
        : "此空间将暂停调用模型，已保存的密钥和历史用量仍然保留。",
  };
});
</script>
<template>
  <AdminFormLayout
    :form-id="saved ? formId : undefined"
    :label="platform ? 'AI 服务策略' : 'AI 模型设置'"
    @submit="request('save')"
  >
    <PageSkeleton
      v-if="!saved && (busy || !loadError)"
      class="max-w-none p-0"
      label="正在读取 AI 设置"
    />
    <LoadError v-else-if="!saved" :error="loadError" @retry="load" />
    <template v-else>
      <Field orientation="horizontal">
        <FieldContent>
          <FieldLabel for="ai-enabled">启用{{ scope }} AI 写作</FieldLabel>
          <FieldDescription v-if="platform"
            >各空间使用各自的模型和密钥。关闭后仍可编辑文档和使用本地整理。</FieldDescription
          >
          <FieldDescription v-else-if="service?.platformEnabled"
            >建议先保存配置并测试连接，再开启服务。作者确认后才会发送所选材料。</FieldDescription
          >
          <FieldDescription v-else
            >平台暂未开放 AI
            服务。可以先保存配置，待平台开放后测试连接。</FieldDescription
          >
        </FieldContent>
        <Switch id="ai-enabled" v-model="form.enabled" :disabled="blocked" />
      </Field>
      <template v-if="service">
        <div v-if="!service.platformEnabled && user.admin">
          <Button
            type="button"
            size="sm"
            variant="outline"
            :disabled="busy"
            @click="go('#admin/ai')"
            >管理全站 AI 服务</Button
          >
        </div>
        <Separator />
        <Field :data-invalid="!!issues.endpoint">
          <FieldLabel for="ai-endpoint">服务地址</FieldLabel>
          <Input
            id="ai-endpoint"
            v-model="form.endpoint"
            type="url"
            placeholder="https://api.example.com/v1"
            autocomplete="off"
            :disabled="blocked"
            required
            :aria-invalid="!!issues.endpoint"
            :aria-describedby="
              issues.endpoint ? 'ai-endpoint-error' : 'ai-endpoint-hint'
            "
            @input="issues.endpoint = issues.apiKey = undefined"
          />
          <FieldError v-if="issues.endpoint" id="ai-endpoint-error">{{
            issues.endpoint
          }}</FieldError>
          <FieldDescription v-else id="ai-endpoint-hint"
            >支持兼容 Chat Completions 的公网 HTTPS 服务，可填写域名地址或以
            /v1、/chat/completions 结尾的路径。</FieldDescription
          >
        </Field>
        <Field :data-invalid="!!issues.model">
          <FieldLabel for="ai-model">模型名称</FieldLabel>
          <Input
            id="ai-model"
            v-model="form.model"
            placeholder="填写服务商提供的模型标识"
            autocomplete="off"
            :disabled="blocked"
            required
            :aria-invalid="!!issues.model"
            :aria-describedby="issues.model ? 'ai-model-error' : undefined"
            @input="issues.model = undefined"
          />
          <FieldError v-if="issues.model" id="ai-model-error">{{
            issues.model
          }}</FieldError>
        </Field>
        <Field :data-invalid="!!issues.apiKey">
          <div class="flex items-center gap-2">
            <FieldLabel for="ai-key">API 密钥</FieldLabel>
            <StatusBadge
              :tone="service.keyConfigured ? 'success' : 'neutral'"
              >{{ service.keyConfigured ? "已配置" : "未配置" }}</StatusBadge
            >
          </div>
          <Input
            id="ai-key"
            v-model="form.apiKey"
            type="password"
            autocomplete="new-password"
            spellcheck="false"
            :placeholder="
              requiredKey ? '填写新的 API 密钥' : '留空沿用已保存的密钥'
            "
            :disabled="blocked"
            :required="requiredKey"
            :aria-invalid="!!issues.apiKey"
            :aria-describedby="issues.apiKey ? 'ai-key-error' : 'ai-key-hint'"
            @input="issues.apiKey = undefined"
          />
          <FieldError v-if="issues.apiKey" id="ai-key-error">{{
            issues.apiKey
          }}</FieldError>
          <FieldDescription v-else id="ai-key-hint"
            >密钥由服务器加密保存。更改服务地址、端口或路径时需重新填写。</FieldDescription
          >
        </Field>
      </template>
      <Separator />
      <div class="grid gap-4">
        <div class="grid gap-1.5">
          <h2 class="font-medium">调用额度</h2>
          <FieldDescription
            >按 UTC 自然日和自然月计次，填 0 表示不限。{{
              platform
                ? "全站额度由所有空间共享，每个账号同时只能发起一次调用。"
                : "平台和空间额度同时生效。"
            }}测试、失败和取消的请求也会计次。</FieldDescription
          >
        </div>
        <div
          class="grid grid-cols-1 gap-3 @sm/form:grid-cols-2"
          :class="{ '@2xl/form:grid-cols-3': platform }"
        >
          <Field
            v-for="f in limits"
            :key="f.key"
            :data-invalid="!!issues[f.key]"
          >
            <FieldLabel :for="'ai-' + f.key">{{ f.label }}</FieldLabel>
            <Input
              :id="'ai-' + f.key"
              type="number"
              inputmode="numeric"
              v-model="form[f.key]"
              :min="f.min"
              :max="f.max"
              step="1"
              :disabled="blocked"
              required
              :aria-invalid="!!issues[f.key]"
              :aria-describedby="issues[f.key] ? 'ai-err-' + f.key : undefined"
              @input="issues[f.key] = undefined"
            />
            <FieldError v-if="issues[f.key]" :id="'ai-err-' + f.key">{{
              issues[f.key]
            }}</FieldError>
          </Field>
        </div>
      </div>
      <FormError kind="review" :message="verification" />
    </template>
    <template #actions>
      <Button type="submit" :disabled="blocked || !dirty"
        ><ActionLabel
          :busy="busy && operation === 'save'"
          busy-label="保存中…"
          label="保存设置"
      /></Button>
      <Button
        type="button"
        variant="outline"
        class="min-w-30"
        :disabled="busy"
        @click="load"
        >{{ stale ? "加载最新设置" : "重新加载" }}</Button
      >
      <Button
        type="button"
        variant="ghost"
        :disabled="busy"
        @click="go('#space/ai-usage')"
        ><ChartNoAxesColumn />查看用量</Button
      >
    </template>
    <template v-if="service?.keyConfigured" #after>
      <Separator />
      <Field orientation="horizontal">
        <FieldContent>
          <FieldLabel>连接测试</FieldLabel>
          <FieldDescription v-if="dirty"
            >请先保存设置，再测试连接。</FieldDescription
          >
          <FieldDescription v-else-if="!service.platformEnabled"
            >平台启用 AI 服务后可以测试连接。</FieldDescription
          >
          <FieldDescription v-else-if="probe" class="wrap-anywhere"
            >{{ probe.host }} · {{ probe.model }} ·
            {{ probe.durationMs }} ms</FieldDescription
          >
          <FieldDescription v-else
            >仅发送固定的测试消息，不包含文档内容。</FieldDescription
          >
        </FieldContent>
        <Button
          variant="outline"
          type="button"
          :disabled="!canProbe"
          @click="request('probe')"
          ><Plug /><ActionLabel
            :busy="busy && operation === 'probe'"
            busy-label="测试中…"
            label="测试连接"
        /></Button>
      </Field>
      <Field orientation="horizontal">
        <FieldContent>
          <FieldLabel>清除模型配置</FieldLabel>
          <FieldDescription
            >关闭服务并删除密钥、模型名称与服务地址。</FieldDescription
          >
        </FieldContent>
        <Button
          type="button"
          variant="destructive"
          :disabled="blocked"
          @click="request('clear')"
          ><Trash2 />清除配置</Button
        >
      </Field>
    </template>
  </AdminFormLayout>
  <ActionDialog
    v-model:open="confirm"
    v-bind="confirmation"
    :busy="busy"
    :danger="operation === 'clear'"
    @submit="execute"
  />
</template>
