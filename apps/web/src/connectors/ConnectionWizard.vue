<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from "vue";
import { ArrowRight, Check } from "@lucide/vue";
import { toast } from "@/lib/feedback";
import { focusInvalid } from "@/team/team";
import { useSpaces } from "@/spaces/context";
import DialogLayout from "@/components/DialogLayout.vue";
import DialogBody from "@/components/DialogBody.vue";
import FormError from "@/components/FormError.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogHeader,
  DialogFooter,
  DialogTitle,
  DialogDescription,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import {
  Field,
  FieldDescription,
  FieldLabel,
  FieldError,
} from "@/components/ui/field";
import { Separator } from "@/components/ui/separator";
import {
  permissions,
  type Overview,
  type Connection,
  type Target,
} from "./types";
import {
  target,
  recording,
  choices,
  locate,
  locationName,
  key,
  invalidRules,
} from "./routing";
import { useChange } from "./changes";
import ScopePicker from "./ScopePicker.vue";
import Preferences from "./Preferences.vue";
import Verification from "./Verification.vue";
import Prompt from "./Prompt.vue";
const props = defineProps<{ data: Overview; stale: boolean }>();
const emit = defineEmits<{ refresh: [] }>();
const { user } = useSpaces();
const names = ["基本信息", "访问授权", "写作偏好", "连接验证"];
const { busy, change, review } = useChange(() => emit("refresh"));
const prompt = useTemplateRef("prompt");
const open = ref(false);
const draft = ref<Connection>();
const baseline = ref("");
const step = ref(1);
const days = ref<number | string>(90);
const secret = ref("");
const copied = ref(false);
const attempted = ref(false);
const source = computed(() =>
  props.data.connections.find((c) => c.id === draft.value?.id),
);
const count = computed(() => draft.value?.scopes.length ?? 0);
function start(existing?: Connection) {
  const fresh: Connection = {
    id: "",
    name: "Codex · MacBook",
    status: "",
    expiresAt: "",
    lastUsedAt: "",
    version: 0,
    client: "codex",
    scopes: [],
    permissions: recording.filter((p) =>
      props.data.locations.some((l) => l.permissions.includes(p)),
    ),
    destination: target(),
    rules: [],
    smart: true,
    templateId: props.data.templates[0]?.id || "issue",
  };
  baseline.value = JSON.stringify(existing ?? fresh);
  draft.value = JSON.parse(baseline.value);
  step.value = 1;
  days.value = Math.min(90, props.data.policy.maxDays);
  secret.value = "";
  copied.value = false;
  review.value = "";
  attempted.value = false;
  open.value = true;
}
function verify(c: Connection, token = "") {
  draft.value = c;
  step.value = 4;
  secret.value = token;
  copied.value = false;
  review.value = "";
  open.value = true;
}
async function close() {
  if (busy.value || !open.value) return;
  if (secret.value && !copied.value) {
    if (
      (await prompt.value?.ask(
        "令牌还未复制",
        "关闭后无法再查看这枚令牌。连接会保留，如未保存令牌需要重置。",
        "仍然关闭",
        true,
      )) !== "yes"
    )
      return;
  } else if (
    step.value < 4 &&
    JSON.stringify(draft.value) !== baseline.value &&
    (await prompt.value?.ask(
      "放弃未保存的设置？",
      "已填写的授权与偏好不会生效。",
      "放弃设置",
      true,
    )) !== "yes"
  )
    return;
  open.value = false;
  secret.value = "";
}
const nameError = computed(() => {
  const name = draft.value?.name.trim();
  if (!name) return "请填写连接名称。";
  if (
    props.data.connections.some(
      (c) =>
        c.name.toLowerCase() === name.toLowerCase() && draft.value?.id !== c.id,
    )
  )
    return "名称已存在，请加上设备或用途。";
  return "";
});
const daysError = computed(() =>
  !draft.value?.id &&
  (!Number.isInteger(Number(days.value)) ||
    Number(days.value) < 1 ||
    Number(days.value) > props.data.policy.maxDays)
    ? "请输入 1 至 " + props.data.policy.maxDays + " 之间的整数。"
    : "",
);
const expiry = computed(() =>
  new Date(Date.now() + Number(days.value) * 86400000).toLocaleDateString(
    "zh-CN",
  ),
);
const selected = computed(
  () => draft.value?.scopes.map((s) => locate(props.data, s)) ?? [],
);
const writable = computed(
  () => selected.value.filter((l) => l?.permissions.includes("create")).length,
);
const scopeError = computed(() => {
  const c = draft.value!;
  if (!count.value || count.value > 200) return "请选择 1 至 200 个授权位置。";
  if (!c.permissions.length) return "请至少允许一项操作。";
  if (selected.value.some((l) => !l))
    return "部分位置已不可用，请清空范围后重新选择。";
  if (
    selected.value.some(
      (l) => !l?.permissions.some((p) => c.permissions.includes(p)),
    )
  )
    return "部分位置没有可用操作，请调整授权。";
  const invalid = c.permissions.filter(
    (p) => !selected.value.some((l) => l?.permissions.includes(p)),
  );
  if (invalid.length)
    return (
      invalid.map((k) => permissions[k]).join("、") + "不可用，请取消相应授权。"
    );
  return "";
});
function path(t: Target) {
  return locationName(locate(props.data, t));
}
function difference(from: Connection, to: Connection) {
  return (
    [
      ...from.scopes
        .filter((t) => !to.scopes.some((s) => key(s) === key(t)))
        .map(path),
      ...from.permissions
        .filter((p) => !to.permissions.includes(p))
        .map((k) => permissions[k]),
    ].join("、") || "无"
  );
}
const issue = computed(() => {
  if (props.stale || !props.data.policy.enabled)
    return "当前授权状态不可用，请重新加载。";
  if (step.value === 1) return "";
  if (
    step.value === 3 &&
    draft.value?.id &&
    draft.value.version !== source.value?.version
  )
    return "连接已变更，请关闭后重新核对。";
  return (
    scopeError.value ||
    (step.value === 3 ? invalidRules(props.data, draft.value!) : "")
  );
});
watch(step, () => (attempted.value = false));
async function advance() {
  const c = draft.value!;
  if (busy.value) return;
  attempted.value = true;
  if (step.value === 1 && (nameError.value || daysError.value)) {
    focusInvalid("connector-wizard");
    return;
  }
  if (issue.value) return;
  if (step.value === 2) {
    const options = choices(props.data, c);
    if (!c.destination.bookId && options.length === 1)
      c.destination = target(options[0]);
  }
  if (step.value < 3) {
    step.value++;
    return;
  }
  const data: Connection = {
    ...c,
    name: c.name.trim(),
    rules: c.rules.map((r) => ({ ...r, project: r.project.trim() })),
  };
  if (!c.permissions.includes("create")) {
    data.destination = target();
    data.rules = [];
    data.smart = false;
    data.templateId = "issue";
  }
  if (
    c.id &&
    (await prompt.value?.ask(
      "保存新的授权范围？",
      "新增　" +
        difference(c, source.value!) +
        "\n移除　" +
        difference(source.value!, c) +
        "\n旧的待确认请求将失效，需重新发起。",
      "确认保存",
    )) !== "yes"
  )
    return;
  void change(
    {
      action: c.id ? "update" : "create",
      connection: data,
      days: c.id ? undefined : Number(days.value),
    },
    (result) => {
      if (c.id) {
        open.value = false;
        toast.success("授权设置已保存");
        return;
      }
      if (result.connection && result.token)
        verify(result.connection, result.token);
      else review.value = "请先核对连接列表。如已创建连接，请重置令牌。";
    },
  );
}
defineExpose({ start, verify });
</script>
<template>
  <Dialog :open="open" @update:open="!$event && close()">
    <DialogLayout
      id="connector-wizard"
      size="workspace"
      :show-close-button="!busy"
    >
      <DialogHeader class="pr-6 text-left">
        <DialogTitle>{{
          step === 4 ? "连接验证" : draft?.id ? "编辑授权" : "新建连接"
        }}</DialogTitle>
        <DialogDescription class="truncate"
          >{{ draft?.name }} · {{ user.name }}</DialogDescription
        >
      </DialogHeader>
      <div class="hidden shrink-0 items-center justify-between gap-3 md:flex">
        <template v-for="(name, i) in names" :key="name"
          ><Separator v-if="i" class="min-w-0 flex-1" />
          <div
            class="flex shrink-0 items-center gap-2 text-sm"
            :aria-current="i + 1 === step ? 'step' : undefined"
          >
            <StatusBadge :tone="i + 1 <= step ? 'success' : 'neutral'"
              ><Check v-if="i + 1 < step" class="size-4" /><template v-else>{{
                i + 1
              }}</template></StatusBadge
            >
            {{ name }}
          </div></template
        >
      </div>
      <div class="text-sm font-medium md:hidden">
        第 {{ step }} / 4 步 · {{ names[step - 1] }}
      </div>
      <Separator />
      <DialogBody :key="step" class="flex-1">
        <div class="grid min-w-0 gap-5 p-1" v-if="draft">
          <template v-if="step === 1">
            <Field
              ><FieldLabel>客户端</FieldLabel
              ><FieldDescription
                >Codex · 使用独立访问令牌连接</FieldDescription
              ></Field
            >
            <Field
              ><FieldLabel for="connector-name">连接名称</FieldLabel
              ><Input
                id="connector-name"
                v-model="draft.name"
                :aria-invalid="attempted && !!nameError"
                aria-describedby="connector-name-error"
                maxlength="64"
                autocomplete="off"
              /><FieldError
                v-if="attempted && nameError"
                id="connector-name-error"
                >{{ nameError }}</FieldError
              ></Field
            >
            <Field v-if="!draft.id"
              ><FieldLabel for="connector-days">有效期（天）</FieldLabel
              ><Input
                id="connector-days"
                v-model="days"
                type="number"
                min="1"
                :max="data.policy.maxDays"
                :aria-invalid="attempted && !!daysError"
                aria-describedby="connector-days-error"
              />
              <FieldError
                v-if="attempted && daysError"
                id="connector-days-error"
                >{{ daysError }}</FieldError
              >
              <FieldDescription v-if="!daysError"
                >预计 {{ expiry }} 到期，最多
                {{ data.policy.maxDays }} 天。</FieldDescription
              ></Field
            >
          </template>
          <ScopePicker v-else-if="step === 2" v-model="draft" :data="data" />
          <template v-else-if="step === 3">
            <Preferences v-model="draft" :data="data" />
            <Separator />
            <h3 class="font-medium">核对本次授权</h3>
            <div class="grid gap-2 wrap-anywhere text-sm">
              <p v-for="s in draft.scopes" :key="key(s)">
                {{ path(s) }} ·
                {{
                  locate(data, s)
                    ?.permissions.filter((p) => draft!.permissions.includes(p))
                    .map((p) => permissions[p])
                    .join("、")
                }}
              </p>
              <p v-if="draft.permissions.includes('create')">
                新文章保存为草稿。默认写入 {{ path(draft.destination) }}。
              </p>
              <p
                v-if="
                  !draft.permissions.includes('create') && draft.rules.length
                "
              >
                关闭创建草稿后将清除已有的 {{ draft.rules.length }} 条项目映射。
              </p>
              <FieldDescription
                >自动脱敏并拦截高风险内容。修改原文需逐次确认。{{
                  draft.permissions.includes("publish")
                    ? "发布时仍需确认。"
                    : "发布权限未开启。"
                }}</FieldDescription
              >
            </div>
          </template>
          <Verification
            v-else-if="open"
            :data="data"
            :connection="draft"
            :token="secret"
            @clear="secret = ''"
            @copied="copied = true"
            @refresh="emit('refresh')"
          />
        </div>
      </DialogBody>
      <FormError
        v-if="step < 4 && attempted"
        kind="validation"
        :message="issue"
      />
      <FormError kind="review" :message="review" />
      <DialogFooter class="flex-row flex-wrap items-center justify-end gap-2">
        <template v-if="step < 4">
          <span v-if="step === 2" class="mr-auto text-xs text-muted-foreground"
            >已选 {{ count }} 项 · {{ writable }} 项可创建草稿</span
          >
          <Button variant="ghost" :disabled="busy" @click="close">取消</Button>
          <Button
            v-if="step > 1"
            variant="outline"
            :disabled="busy || !!review"
            @click="step--"
            >上一步</Button
          >
          <Button :disabled="busy || !!review" @click="advance"
            >{{
              step < 3
                ? "下一步"
                : draft?.id
                  ? "核对并保存"
                  : "创建连接并生成令牌"
            }}<ArrowRight v-if="step < 3"
          /></Button>
        </template>
        <Button v-else @click="close">{{
          source?.status === "active" ? "完成" : "稍后完成"
        }}</Button>
      </DialogFooter>
    </DialogLayout>
  </Dialog>
  <Prompt ref="prompt" />
</template>
