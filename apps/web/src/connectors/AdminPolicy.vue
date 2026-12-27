<script setup lang="ts">
import { computed, ref, onMounted, onScopeDispose, useTemplateRef } from "vue";
import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Separator } from "@/components/ui/separator";
import {
  Field,
  FieldLabel,
  FieldDescription,
  FieldError,
} from "@/components/ui/field";
import FormError from "@/components/FormError.vue";
import LoadError from "@/components/LoadError.vue";
import PageSkeleton from "@/components/PageSkeleton.vue";
import AdminFormLayout from "@/components/AdminFormLayout.vue";
import { useSubmit, focusInvalid } from "@/team/team";
import { message, ApiError, writeResultUnknown } from "@/api";
import { useSpaces } from "@/spaces/context";
import { toast } from "@/lib/feedback";
import { permissions, type Level, type Policy } from "./types";
import { connectors } from "./api";
import Prompt from "./Prompt.vue";
import AdminTargets from "./AdminTargets.vue";
const props = defineProps<{ level: Level }>();
const { current } = useSpaces();
const team = props.level === "team";
const readOnly = computed(() => team && current.value.role !== "owner");
const prompt = useTemplateRef("prompt");
const policy = ref<Policy>();
const total = ref(0);
const baseline = ref("");
const initialError = ref("");
const review = ref("");
const tried = ref(false);
const delayed = ref(false);
const dirty = computed(
  () => policy.value && JSON.stringify(policy.value) !== baseline.value,
);
const switches = [
  [
    "enabled",
    team ? "允许团队接入外部助手" : "启用 MCP 服务",
    team
      ? "仍受平台限制和成员实际文集权限约束。"
      : "允许 Codex 等客户端使用已授权的连接。",
  ],
  ["openApi", "启用开放 API", "允许外部应用使用同一套授权与文档操作。"],
  ["personal", "允许个人空间", "成员仍需自行授权具体文集。"],
  ["teams", "允许团队接入", "团队所有者需在团队策略中单独开启。"],
] as const;
const fields = [
  ["maxConnections", "每个账号的连接上限", 100],
  ["maxDays", "令牌最长有效期（天）", 365],
  ["rate", "每分钟请求上限", 6000],
  ["writeRate", "每分钟写入上限", 6000],
  ["retentionDays", "调用记录保留天数", 3650],
] as const;
const { busy, submit } = useSubmit((e) => {
  if (e instanceof ApiError && [401, 403].includes(e.status)) {
    policy.value = undefined;
    initialError.value = message(e);
  } else if (writeResultUnknown(e))
    review.value = "保存结果待核对，请重新加载检查最新策略。";
  else if (e instanceof ApiError && e.status === 409) review.value = message(e);
  else toast.error(message(e));
});
const locked = computed(() => busy.value || readOnly.value || !!review.value);
let timer: number | undefined;
onScopeDispose(() => clearTimeout(timer));
async function load(signal: AbortSignal) {
  timer = window.setTimeout(() => (delayed.value = true), 200);
  try {
    const result = await connectors.policy(props.level, signal);
    if (signal.aborted) return;
    policy.value = result.policy;
    total.value = result.total;
    baseline.value = JSON.stringify(policy.value);
    initialError.value = review.value = "";
    tried.value = false;
  } catch (e) {
    if (signal.aborted) return;
    if (
      policy.value &&
      !(e instanceof ApiError && [401, 403].includes(e.status))
    )
      review.value = "无法核对最新策略，请重新加载。";
    else {
      policy.value = undefined;
      initialError.value = message(e);
    }
  } finally {
    clearTimeout(timer);
    delayed.value = false;
  }
}
onMounted(() => submit(load));
function toggle(key: string, on: boolean) {
  const p = policy.value!;
  p.permissions = on
    ? [...p.permissions, key]
    : p.permissions.filter((k) => k !== key);
}
function limit(k: (typeof fields)[number][0], max: number) {
  return k === "writeRate" ? Math.max(1, Number(policy.value?.rate) || 1) : max;
}
function validate(k: (typeof fields)[number][0], max: number) {
  const n = Number(policy.value?.[k]);
  return !Number.isInteger(n) || n < 1 || n > limit(k, max);
}
async function save() {
  const p = policy.value;
  if (!p || locked.value || !dirty.value) return false;
  tried.value = true;
  if (
    !p.permissions.length ||
    (!team && fields.some(([k, , max]) => validate(k, max)))
  ) {
    focusInvalid("connector-policy");
    return false;
  }
  const data: Policy = JSON.parse(JSON.stringify(p));
  for (const [key] of fields) data[key] = Number(p[key]);
  const opened = team ? data.enabled : data.enabled || data.openApi;
  const summary = team
    ? "允许范围　" +
      (p.users.length ? p.users.length + " 名成员" : "所有成员") +
      " · " +
      (p.books.length ? p.books.length + " 本文集" : "所有文集")
    : "MCP " +
      (p.enabled ? "开启" : "关闭") +
      " · 开放 API " +
      (p.openApi ? "开启" : "关闭");
  const detail = opened
    ? "已授权的连接也会按新策略检查，原有文集权限不变。"
    : "关闭后相应调用会被拒绝，已保存的文章保留。";
  if (
    (await prompt.value?.ask(
      team ? "保存团队助手接入策略？" : "保存全站助手接入策略？",
      summary + "\n策略范围内共 " + total.value + " 条连接。" + detail,
      "确认保存",
      !opened,
    )) !== "yes"
  )
    return false;
  let done = false;
  await submit(async (signal) => {
    await connectors.changePolicy(
      props.level,
      { action: "save", policy: data },
      signal,
    );
    if (signal.aborted) return;
    done = true;
    toast.success("助手接入策略已保存");
    await load(signal);
  });
  return done;
}
async function leave() {
  if (busy.value) return false;
  if (!dirty.value) return true;
  const decision = await prompt.value?.ask(
    "保存接入策略？",
    "切换后未保存的修改会丢失。",
    "保存并切换",
    false,
    "放弃修改",
  );
  return decision === "other" || (decision === "yes" && (await save()));
}
defineExpose({ leave });
</script>
<template>
  <LoadError
    v-if="initialError"
    :error="initialError"
    :loading="busy"
    @retry="submit(load)"
  />
  <AdminFormLayout
    v-else-if="policy"
    label="助手接入策略"
    form-id="connector-policy"
    @submit="save"
  >
    <FieldDescription v-if="readOnly"
      >仅团队所有者可修改策略。你可在授权管理中收回团队授权。</FieldDescription
    >
    <template v-for="[k, title, hint] in switches" :key="k">
      <Field
        v-if="!team || k === 'enabled'"
        orientation="horizontal"
        class="justify-between"
      >
        <div class="grid gap-1">
          <FieldLabel :for="'policy-' + k">{{
            title
          }}</FieldLabel><FieldDescription>{{ hint }}</FieldDescription>
        </div>
        <Switch :id="'policy-' + k" v-model="policy[k]" :disabled="locked" />
      </Field>
    </template>
    <Separator />
    <template v-if="team">
      <AdminTargets
        v-model="policy.users"
        kind="users"
        :disabled="busy"
        :read-only="locked"
      />
      <AdminTargets
        v-model="policy.books"
        kind="books"
        :disabled="busy"
        :read-only="locked"
      />
      <Separator />
    </template>
    <section class="grid gap-4">
      <h2 class="font-medium">允许的操作上限</h2>
      <FieldDescription
        >连接只能申请勾选的操作。覆盖原文、提交审核和发布必须单独确认。</FieldDescription
      >
      <div class="grid gap-4 @sm/form:grid-cols-2 @xl/form:grid-cols-3">
        <FieldLabel v-for="(label, k) in permissions" :key="k">
          <Checkbox
            :model-value="policy.permissions.includes(k)"
            :disabled="locked"
            :aria-invalid="tried && !policy.permissions.length"
            aria-describedby="allowed-error"
            @update:model-value="toggle(k, $event === true)"
          />{{ label }}</FieldLabel
        >
      </div>
      <FieldError id="allowed-error" v-if="tried && !policy.permissions.length"
        >请选择至少一项操作。</FieldError
      >
    </section>
    <template v-if="!team">
      <Separator />
      <h2 class="font-medium">安全策略</h2>
      <FieldDescription
        >每条连接独立限流，写入同时计入请求总数。自动脱敏和高风险内容拦截始终生效。</FieldDescription
      >
      <div class="grid min-w-0 gap-5 @md/form:grid-cols-2">
        <Field v-for="[k, label, max] in fields" :key="k">
          <FieldLabel :for="'policy-' + k">{{ label }}</FieldLabel>
          <Input
            :id="'policy-' + k"
            v-model="policy[k]"
            type="number"
            :disabled="locked"
            min="1"
            :max="limit(k, max)"
            :aria-invalid="tried && validate(k, max)"
            :aria-describedby="k + '-error'"
          />
          <FieldError v-if="tried && validate(k, max)" :id="k + '-error'"
            >请输入 1 至 {{ limit(k, max) }} 之间的整数。</FieldError
          >
        </Field>
      </div>
    </template>
    <FormError kind="review" :message="review" />
    <template #actions>
      <Button v-if="!readOnly" type="submit" :disabled="locked || !dirty"
        >保存策略</Button
      >
      <Button
        type="button"
        variant="outline"
        :disabled="busy"
        @click="submit(load)"
        >重新加载</Button
      >
    </template>
  </AdminFormLayout>
  <PageSkeleton v-else-if="delayed" />
  <Prompt ref="prompt" />
</template>
