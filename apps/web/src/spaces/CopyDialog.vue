<script setup lang="ts">
import ActionLabel from "@/components/ActionLabel.vue";
import { computed, ref, shallowRef, watch } from "vue";
import { ApiError, message, writeResultUnknown, type Book } from "@/api";
import {
  Dialog,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@/components/ui/dialog";
import DialogLayout from "@/components/DialogLayout.vue";
import DialogBody from "@/components/DialogBody.vue";
import FormError from "@/components/FormError.vue";
import { Button } from "@/components/ui/button";
import {
  Field,
  FieldError,
  FieldLabel,
  FieldDescription,
} from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import OptionSelect from "@/components/OptionSelect.vue";
import { SelectItem } from "@/components/ui/select";
import { toast } from "@/lib/feedback";
import { vMotion } from "@/lib/motion";
import { focusInvalid, useSubmit } from "@/team/team";
import { validName } from "@/transfer/model";
import { useSpaces, go } from "./context";
import { spacesApi, size, type Estimate, type CopyInput } from "./api";
import { label } from "./model";
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ book: Book; blocked: boolean }>();
const { ordered, switchTo, directory } = useSpaces();
const teams = computed(() =>
  ordered.value.filter(
    (item) => !item.personal && item.canCreate && item.status === "active",
  ),
);
const targetSpaceId = ref(""),
  name = ref(""),
  mode = ref<CopyInput["mode"]>("published");
const target = computed(() =>
  teams.value.find((s) => s.id === targetSpaceId.value),
);
const estimate = shallowRef<Estimate>();
const conflict = ref("");
const nameError = ref("");
const uncertainTarget = ref("");
let copying = false;
const { submit, busy } = useSubmit((reason) => {
  if (copying && writeResultUnknown(reason)) {
    uncertainTarget.value = targetSpaceId.value;
    conflict.value = "复制结果待确认，请先到目标团队核对。";
  } else if (reason instanceof ApiError && reason.code === "copy_changed")
    conflict.value = reason.message;
  else toast.error(message(reason));
  estimate.value = undefined;
});
watch(
  open,
  (show) => {
    if (show) {
      name.value = props.book.name;
      targetSpaceId.value = teams.value[0]?.id ?? "";
      mode.value = "published";
      estimate.value = undefined;
      nameError.value = uncertainTarget.value = conflict.value = "";
    }
  },
  { immediate: true },
);
watch(
  [targetSpaceId, name, mode, () => props.book.version],
  () => (estimate.value = undefined),
);
function confirm() {
  if (!target.value || props.blocked || uncertainTarget.value) return;
  if (!validName(name.value)) {
    nameError.value = "副本名称需为 1 至 120 个字符，不能包含控制字符。";
    return focusInvalid("copy-to-team");
  }
  const data: CopyInput = {
    name: name.value.trim(),
    targetSpaceId: targetSpaceId.value,
    mode: mode.value,
  };
  void submit(async (signal) => {
    conflict.value = "";
    copying = !!estimate.value;
    if (!estimate.value) {
      const result = await spacesApi.previewCopy(props.book.id, data, signal);
      if (!signal.aborted) estimate.value = result;
      return;
    }
    const { id } = await spacesApi.copy(
      props.book.id,
      { ...data, token: estimate.value.token },
      signal,
    );
    if (signal.aborted) return;
    copying = false;
    open.value = false;
    toast.success("副本已保存为团队草稿");
    await switchTo(data.targetSpaceId, "#book/" + id);
  });
}
function checkCopy() {
  if (!uncertainTarget.value || busy.value) return;
  open.value = false;
  void switchTo(uncertainTarget.value, "");
}
</script>
<template>
  <Dialog :open="open" @update:open="!busy && (open = $event)">
    <DialogLayout size="form" :show-close-button="!busy">
      <DialogHeader>
        <DialogTitle>复制到团队</DialogTitle>
      </DialogHeader>
      <DialogBody class="flex-1">
        <DialogDescription class="mb-3 wrap-anywhere"
          >个人空间中的「{{
            book.name
          }}」会保留。副本归目标团队，初始仅负责人可见。</DialogDescription
        >
        <form
          v-if="teams.length"
          id="copy-to-team"
          novalidate
          class="grid grid-cols-1 gap-4 p-1"
          @submit.prevent="confirm"
        >
          <Field
            ><FieldLabel for="copy-target">目标团队</FieldLabel
            ><OptionSelect
              id="copy-target"
              v-model="targetSpaceId"
              :disabled="busy || !!uncertainTarget"
            >
              <SelectItem
                v-for="team in teams"
                :key="team.id"
                :value="team.id"
                >{{ label(team) }}</SelectItem
              >
            </OptionSelect></Field
          >
          <Field :data-invalid="!!nameError"
            ><FieldLabel for="copy-name">副本名称</FieldLabel
            ><Input
              v-model="name"
              id="copy-name"
              maxlength="120"
              required
              :disabled="busy || !!uncertainTarget"
              :aria-invalid="!!nameError"
              :aria-describedby="nameError ? 'copy-name-error' : undefined"
              @input="nameError = ''"
            />
            <FieldError id="copy-name-error" v-if="nameError">{{
              nameError
            }}</FieldError></Field
          >
          <Field
            ><FieldLabel for="copy-mode">复制范围</FieldLabel
            ><OptionSelect
              v-model="mode"
              id="copy-mode"
              :disabled="busy || !!uncertainTarget"
            >
              <SelectItem value="published">仅已发布文档</SelectItem
              ><SelectItem value="latest"
                >包含最新草稿</SelectItem
              > </OptionSelect
            ><FieldDescription
              >不复制历史、讨论、导入包、分享或成员权限。</FieldDescription
            ></Field
          >
          <div
            v-if="estimate && target"
            v-motion:layout
            class="grid gap-1 text-sm wrap-anywhere"
            role="status"
          >
            <strong>即将复制到 {{ label(target) }}</strong>
            <p>
              {{ estimate.documents }} 篇文档 ·
              {{ estimate.attachments }} 个附件 · {{ size(estimate.bytes) }}
            </p>
            <p v-if="estimate.missingLinks">
              {{ estimate.missingLinks }} 处引用无法带入，请核对范围。
            </p>
          </div>
          <FormError kind="review" v-if="conflict" :message="conflict" />
        </form>
        <p v-else class="text-sm text-muted-foreground">
          还没有可创建文集的团队。请先创建或加入团队，或联系团队管理员授权。
        </p>
      </DialogBody>
      <DialogFooter>
        <Button variant="outline" :disabled="busy" @click="open = false"
          >取消</Button
        >
        <Button
          v-if="uncertainTarget && target"
          :disabled="busy || blocked"
          @click="checkCopy"
          >前往团队核对</Button
        >
        <Button
          v-else-if="teams.length"
          form="copy-to-team"
          type="submit"
          :disabled="busy || blocked || !target || !!uncertainTarget"
          ><ActionLabel
            :busy="busy"
            :label="estimate ? '确认复制' : '预览副本'"
        /></Button>
        <Button
          v-else
          @click="go(directory.canCreateTeam ? '#teams/new' : '#teams/join')"
          >{{ directory.canCreateTeam ? "创建团队" : "加入团队" }}</Button
        >
      </DialogFooter>
    </DialogLayout>
  </Dialog>
</template>
