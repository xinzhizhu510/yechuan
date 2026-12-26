<script setup lang="ts">
import { computed, ref, shallowRef, watch } from "vue";
import { ApiError, message, writeResultUnknown } from "@/api";
import { toast } from "@/lib/feedback";
import { useSubmit } from "@/team/team";
import ActionDialog from "@/spaces/ActionDialog.vue";
import { useSpaces } from "@/spaces/context";
import FormError from "@/components/FormError.vue";
import LoadError from "@/components/LoadError.vue";
import PageSkeleton from "@/components/PageSkeleton.vue";
import { Button } from "@/components/ui/button";
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldLabel,
} from "@/components/ui/field";
import { Switch } from "@/components/ui/switch";
import { aiAdmin, type AiPermission, type PermissionTarget } from "./api";

const props = defineProps<{ target?: PermissionTarget; disabled?: boolean }>();
const emit = defineEmits<{ refresh: [] }>();
const open = defineModel<boolean>("open", { required: true });
const { refresh } = useSpaces();
const current = shallowRef<AiPermission>();
const enabled = ref(false);
const stale = ref(false);
const saving = ref(false);
const loadError = ref("");
const verification = ref("");
const book = computed(() => props.target?.kind === "book");
const { busy, submit, cancel } = useSubmit((reason) => {
  if (reason instanceof ApiError && [401, 403, 404].includes(reason.status)) {
    current.value = undefined;
    open.value = false;
    if (reason.status !== 401) {
      toast.error(message(reason));
      emit("refresh");
      if (!book.value)
        void refresh().catch(() =>
          toast.error("暂时无法刷新团队，请重新加载。"),
        );
    }
    return;
  }
  if (!current.value) {
    loadError.value = message(reason);
    return;
  }
  if (saving.value && reason instanceof ApiError && reason.status === 409) {
    stale.value = true;
    verification.value = message(reason);
  } else if (saving.value && writeResultUnknown(reason)) {
    stale.value = true;
    verification.value = "保存结果尚未确认，请重新加载后核对。";
  } else toast.error(message(reason));
});
function load() {
  const target = props.target;
  if (!target || !open.value || busy.value) return;
  saving.value = false;
  loadError.value = "";
  void submit(async (signal) => {
    const initial = await aiAdmin.getPermission(target, signal);
    if (signal.aborted) return;
    current.value = initial;
    enabled.value = initial.enabled;
    verification.value = "";
    stale.value = false;
  });
}
watch(
  [open, () => props.target?.id],
  () => {
    cancel();
    if (!open.value) return;
    current.value = undefined;
    stale.value = false;
    verification.value = "";
    load();
  },
  { immediate: true },
);
const blocked = computed(
  () =>
    !!props.disabled ||
    busy.value ||
    stale.value ||
    !current.value ||
    enabled.value === current.value.enabled,
);
function save() {
  const target = props.target;
  const initial = current.value;
  if (blocked.value || !target || !initial) return;
  saving.value = true;
  void submit(async (signal) => {
    // 成员和文集的 AI 策略分别持有自己的版本，不修改普通权限或文集版本。
    await aiAdmin.savePermission(
      target,
      { enabled: enabled.value, version: initial.version },
      signal,
    );
    if (signal.aborted) return;
    open.value = false;
    toast.success(book.value ? "文集 AI 权限已保存" : "成员 AI 权限已保存");
  });
}
</script>
<template>
  <ActionDialog
    v-model:open="open"
    size="compact"
    :title="book ? 'AI 内容保护' : '成员 AI 权限'"
    :description="(book ? '文集' : '团队成员') + '「' + target?.name + '」'"
    :busy="busy && saving"
    :blocked="blocked"
    confirm="保存设置"
    @submit="save"
  >
    <PageSkeleton
      v-if="!current && busy"
      label="正在读取 AI 权限"
      class="p-0"
    />
    <LoadError v-else-if="!current" :error="loadError" @retry="load" />
    <template v-else>
      <Field orientation="horizontal">
        <FieldContent>
          <FieldLabel for="ai-permission">{{
            book ? "允许将文集内容发送给模型" : "允许在本团队使用 AI 写作"
          }}</FieldLabel>
          <FieldDescription id="ai-permission-hint"
            >{{
              book
                ? "关闭后，文集内的文档不能用于 AI 写作，也不能作为其他文档的 AI 参考资料。"
                : "关闭后，此成员在本团队无法使用 AI 写作，不影响其个人空间或其他团队。"
            }}开启后仍需满足平台、空间和文档权限要求。</FieldDescription
          >
        </FieldContent>
        <Switch
          id="ai-permission"
          v-model="enabled"
          aria-describedby="ai-permission-hint"
          :disabled="busy || stale || disabled"
        />
      </Field>
      <FormError kind="review" :message="verification" />
      <div v-if="stale">
        <Button variant="outline" type="button" :disabled="busy" @click="load"
          >重新加载权限</Button
        >
      </div>
    </template>
  </ActionDialog>
</template>
