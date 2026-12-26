<script setup lang="ts">
import ActionLabel from "@/components/ActionLabel.vue";
import { ref, shallowRef, computed, onMounted, watch } from "vue";
import AdminFormLayout from "@/components/AdminFormLayout.vue";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import {
  Field,
  FieldLabel,
  FieldDescription,
  FieldError,
} from "@/components/ui/field";
import { Separator } from "@/components/ui/separator";
import { ApiError, message } from "@/api";
import { toast } from "@/lib/feedback";
import { vMotion } from "@/lib/motion";
import { focusInvalid, useSubmit } from "@/team/team";
import { useSpaces, go } from "./context";
import { spacesApi, date, kinds, type Invite } from "./api";
import { parseInvite } from "./model";
const props = defineProps<{ code: string }>();
const { directory, user, switchTo, logout } = useSpaces();
const input = ref(props.code),
  codeError = ref(""),
  reasonError = ref(""),
  reason = ref("");
const invite = shallowRef<Invite>();
const joined = computed(() =>
  directory.value.items.some(
    (item) => item.status === "active" && item.id === invite.value?.spaceId,
  ),
);
const { submit, busy } = useSubmit((e) => {
  if (e instanceof ApiError && e.code === "invalid_reason") {
    reasonError.value = e.message;
    return focusInvalid("join-team");
  }
  toast.error(message(e));
});
watch(input, () => {
  invite.value = undefined;
  codeError.value = reasonError.value = reason.value = "";
});
function preview() {
  const code = parseInvite(input.value);
  if (!code) {
    codeError.value = "请输入有效的邀请码或完整邀请链接。";
    focusInvalid("join-team");
    return;
  }
  void submit(async (signal) => {
    invite.value = await spacesApi.preview(code, signal);
  });
}
onMounted(() => {
  if (props.code) preview();
});
function join() {
  if (!invite.value) return preview();
  if (joined.value) return switchTo(invite.value.spaceId, "");
  void submit(async (signal) => {
    const result = await spacesApi.join(
      { code: parseInvite(input.value), reason: reason.value.trim() },
      signal,
    );
    if (signal.aborted) return;
    if (result.status === "pending") {
      toast.success("申请已提交，请等待团队管理员审批。");
      go("#teams/requests");
    } else {
      toast.success("已加入团队");
      await switchTo(result.id, "");
    }
  });
}
function changeAccount() {
  const code = parseInvite(input.value);
  void logout(code);
}
</script>
<template>
  <AdminFormLayout form-id="join-team" label="加入团队" @submit="join">
    <Field :data-invalid="!!codeError"
      ><FieldLabel for="invite-code">邀请码或邀请链接</FieldLabel
      ><Input
        id="invite-code"
        v-model="input"
        :disabled="busy"
        required
        autocomplete="off"
        maxlength="1024"
        placeholder="输入邀请码或粘贴邀请链接"
        :aria-invalid="!!codeError"
        :aria-describedby="
          codeError ? 'invite-code-error invite-account' : 'invite-account'
        "
      />
      <FieldError v-if="codeError" id="invite-code-error">{{
        codeError
      }}</FieldError>
      <FieldDescription id="invite-account" class="wrap-anywhere"
        >当前账号为
        {{ user.name }}。加入团队不会带入个人文集。</FieldDescription
      >
    </Field>
    <div v-if="invite" v-motion:layout class="grid min-w-0 gap-6">
      <Separator />
      <div class="grid gap-2 text-sm wrap-anywhere">
        <h2 class="text-base font-medium">
          {{ invite.spaceName }} · {{ invite.spaceCode }}
        </h2>
        <p>
          {{ invite.inviter }} 邀请你加入 · {{ kinds[invite.kind] }} ·
          {{ date(invite.expiresAt) }} 到期
        </p>
        <p>
          {{
            joined
              ? "你已加入该团队。"
              : "加入后，你可以阅读团队全员可见的已发布文档。其他文集需单独授权。"
          }}
        </p>
      </div>
      <Field
        v-if="invite.kind === 'review' && !joined"
        :data-invalid="!!reasonError"
      >
        <FieldLabel for="join-reason">申请说明（选填）</FieldLabel
        ><Textarea
          id="join-reason"
          :aria-invalid="!!reasonError"
          :aria-describedby="
            reasonError ? 'join-reason-error' : 'join-reason-description'
          "
          @input="reasonError = ''"
          v-model="reason"
          maxlength="200"
          :disabled="busy"
        />
        <FieldError v-if="reasonError" id="join-reason-error">{{
          reasonError
        }}</FieldError>
        <FieldDescription v-else id="join-reason-description"
          >团队管理员审批通过后才会加入。</FieldDescription
        >
      </Field>
    </div>
    <template #actions>
      <Button type="submit" class="min-w-30" :disabled="busy || !input.trim()">
        <ActionLabel
          :busy="busy"
          :label="
            !invite
              ? '查看邀请'
              : joined
                ? '进入团队'
                : invite.kind === 'review'
                  ? '提交加入申请'
                  : '确认加入'
          "
        />
      </Button>
      <Button type="button" variant="outline" @click="go('#teams')"
        >暂不加入</Button
      >
      <Button
        :class="{ invisible: !input.trim() && !codeError }"
        type="button"
        variant="ghost"
        :disabled="busy || (!input.trim() && !codeError)"
        @click="changeAccount"
        >更换账号</Button
      >
    </template>
  </AdminFormLayout>
</template>
