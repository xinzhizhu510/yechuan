<script setup lang="ts">
import { computed, ref, watch } from "vue";
import StandaloneLayout from "@/components/StandaloneLayout.vue";
import { toast } from "@/lib/feedback";
import { vMotion } from "@/lib/motion";
import { ApiError, message, type User } from "@/api";
import { identityApi, nicknameProblem } from "./api";
import { useSubmit, focusInvalid } from "@/team/team";
import ProfileAvatar from "./ProfileAvatar.vue";
import { avatarFor, avatarOptions } from "./avatars";
import { Button } from "@/components/ui/button";
import AdminFormLayout from "@/components/AdminFormLayout.vue";
import PageColumn from "@/components/PageColumn.vue";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
  FieldLegend,
  FieldSet,
} from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Tabs, TabsList, TabsTrigger, TabsContent } from "@/components/ui/tabs";
import { Separator } from "@/components/ui/separator";
import BrandMark from "@/components/BrandMark.vue";
import BrandFooter from "@/components/BrandFooter.vue";
import PasswordForm from "./PasswordForm.vue";
import DeviceList from "./DeviceList.vue";
import RecoveryForm from "./RecoveryForm.vue";

const props = defineProps<{ user: User }>();
const emit = defineEmits<{ changed: [user: User]; logout: [] }>();
const nickname = ref(
  props.user.nickname === props.user.name ? "" : props.user.nickname,
);
const displayName = computed(() => nickname.value.trim() || props.user.name);
const avatar = ref(avatarFor(props.user.avatar).id);
const nicknameError = ref("");
const passwordVersion = ref(0);
const { busy, submit } = useSubmit((e) => {
  if (e instanceof ApiError && e.code === "invalid_nickname") {
    nicknameError.value = e.message;
    focusInvalid("profile");
  } else toast.error(message(e));
});
watch(nickname, () => (nicknameError.value = ""));
function save() {
  nicknameError.value = nicknameProblem(nickname.value);
  if (nicknameError.value) return focusInvalid("profile");
  submit(async (signal) => {
    const next = await identityApi.profile(
      nickname.value.trim(),
      avatar.value,
      signal,
    );
    if (signal.aborted) return;
    toast.success("个人资料已保存");
    emit("changed", next);
  });
}
</script>
<template>
  <StandaloneLayout v-if="user.mustChangePassword">
    <header class="flex h-16 items-center justify-between gap-2 px-5">
      <BrandMark />
      <Button type="button" variant="outline" @click="emit('logout')"
        >退出登录</Button
      >
    </header>
    <main
      v-motion:page
      class="mx-auto grid w-full max-w-md flex-1 content-center gap-5 px-5 py-8"
    >
      <h1 class="text-2xl font-semibold">更换临时密码</h1>
      <p class="wrap-anywhere text-sm text-muted-foreground">
        账号「{{
          user.name
        }}」正在使用临时密码。请先设置自己的密码，再进入页川。
      </p>
      <PasswordForm @changed="emit('changed', $event)" />
    </main>
    <BrandFooter />
  </StandaloneLayout>
  <Tabs
    v-else
    default-value="profile"
    class="min-h-0 min-w-0 flex-1 gap-6 [@media(max-height:540px)]:gap-3"
  >
    <PageColumn class="flex shrink-0">
      <TabsList aria-label="个人资料与账号安全" class="max-w-full">
        <TabsTrigger value="profile">个人资料</TabsTrigger>
        <TabsTrigger value="security">账号安全</TabsTrigger>
        <TabsTrigger value="devices">登录设备</TabsTrigger>
      </TabsList>
    </PageColumn>
    <TabsContent value="profile" class="flex min-h-0 min-w-0 flex-col">
      <AdminFormLayout form-id="profile" label="个人资料" @submit="save">
        <div class="flex items-center gap-3">
          <ProfileAvatar
            :avatar="avatar"
            :name="displayName"
            class="size-16 text-xl"
          />
          <div class="min-w-0">
            <h2 class="wrap-anywhere font-medium">
              {{ displayName }}
            </h2>
            <p class="wrap-anywhere text-sm text-muted-foreground">
              登录账号 · {{ user.name }}
            </p>
          </div>
        </div>
        <FieldSet class="min-w-0 gap-2">
          <FieldLegend variant="label">头像</FieldLegend>
          <div class="flex flex-wrap gap-2">
            <Tooltip v-for="option in avatarOptions" :key="option.id">
              <TooltipTrigger as-child>
                <Button
                  type="button"
                  size="icon-lg"
                  class="size-12"
                  :aria-pressed="avatar === option.id"
                  :aria-label="option.label"
                  :variant="avatar === option.id ? 'default' : 'ghost'"
                  :disabled="busy"
                  @click="avatar = option.id"
                >
                  <ProfileAvatar
                    :avatar="option.id"
                    :name="displayName"
                    class="size-10"
                  />
                </Button>
              </TooltipTrigger>
              <TooltipContent>{{ option.label }}</TooltipContent>
            </Tooltip>
          </div>
        </FieldSet>
        <Field :data-invalid="!!nicknameError">
          <FieldLabel for="profile-nickname">昵称</FieldLabel>
          <Input
            id="profile-nickname"
            v-model="nickname"
            autocomplete="nickname"
            :placeholder="user.name"
            :disabled="busy"
            :aria-invalid="!!nicknameError"
            :aria-describedby="
              nicknameError ? 'profile-error' : 'profile-description'
            "
          />
          <FieldError v-if="nicknameError" id="profile-error">{{
            nicknameError
          }}</FieldError>
          <FieldDescription v-else id="profile-description"
            >最多 32
            个字符，留空时使用账号名。所有团队共用这份资料。</FieldDescription
          >
        </Field>
        <template #actions>
          <Button type="submit" :disabled="busy">保存资料</Button>
        </template>
      </AdminFormLayout>
    </TabsContent>
    <TabsContent value="security" class="flex min-h-0 min-w-0 flex-col">
      <AdminFormLayout label="账号安全">
        <h2 class="text-base font-medium">登录密码</h2>
        <PasswordForm
          in-settings
          @changed="
            passwordVersion++;
            emit('changed', $event);
          "
        />
        <Separator />
        <h2 class="text-base font-medium">一次性恢复码</h2>
        <RecoveryForm :key="passwordVersion" />
      </AdminFormLayout>
    </TabsContent>
    <TabsContent value="devices" class="flex min-h-0 min-w-0 flex-col"
      ><DeviceList
    /></TabsContent>
  </Tabs>
</template>
