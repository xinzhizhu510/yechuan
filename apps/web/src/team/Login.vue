<script setup lang="ts">
import { computed, ref, watch } from "vue";
import StandaloneLayout from "@/components/StandaloneLayout.vue";
import { defineAsyncPage } from "@/lib/asyncPage";
import { vMotion } from "@/lib/motion";
import { useMediaQuery } from "@vueuse/core";
import { useField, useForm } from "vee-validate";
import { ArrowRight, BookOpen, RefreshCw } from "@lucide/vue";
import { ApiError, message, type User } from "@/api";
import BrandFooter from "@/components/BrandFooter.vue";
import BrandMark from "@/components/BrandMark.vue";
import CredentialInput from "@/components/CredentialInput.vue";
import CredentialsFields from "@/components/CredentialsFields.vue";
import ThemeMenu from "@/components/ThemeMenu.vue";
import { Button } from "@/components/ui/button";
import {
  FieldGroup,
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
} from "@/components/ui/field";
import { Spinner } from "@/components/ui/spinner";
import { toast } from "@/lib/feedback";
import { sessionApi } from "./api";
import catNotebook from "./artwork/cat-notebook.webp";
import { focusInvalid, useSubmit } from "./team";
import type { Registration } from "@/account/api";
import RegistrationSelect from "@/account/RegistrationSelect.vue";

const Onboarding = defineAsyncPage(() => import("@/account/Onboarding.vue"));
const PasswordForm = defineAsyncPage(
  () => import("@/account/PasswordForm.vue"),
);

const props = defineProps<{
  setup: boolean;
  demoAvailable?: boolean;
  demoError?: string;
  description?: string;
  registration?: Registration;
  inviteCode?: string;
}>();
const emit = defineEmits<{
  authenticated: [user: User];
  demo: [];
  reloadSession: [];
  invite: [code: string];
}>();
const sideBySide = useMediaQuery("(width > 800px) and (height > 640px)");
const tall = useMediaQuery("(height > 700px)");
const compact = useMediaQuery("(max-height: 540px)");
const initialized = ref(false);
const registrationMode = ref<Registration>("open");
const mode = ref<"login" | "register" | "recover" | "change">("login");
const pending = ref(false);
function selectMode(next: typeof mode.value) {
  resetForm();
  pending.value = false;
  mode.value = next;
}
const intro = computed(() => {
  if (mode.value === "change")
    return { title: "更换临时密码", description: "设置新密码后继续访问分享。" };
  if (mode.value === "register")
    return {
      title: "注册页川",
      description: "创建账号后，你将拥有独立的个人空间。",
    };
  if (mode.value === "recover")
    return {
      title: "找回密码",
      description:
        "请使用一次性恢复码。遗失恢复码时，请联系平台管理员核验身份。",
    };
  if (initialized.value)
    return {
      title: "初始化已完成",
      description: "平台已有管理员，请前往登录。",
    };
  if (props.setup)
    return {
      title: "创建管理员账号",
      description: "首次使用页川，请设置平台管理员和注册方式。",
    };
  // 横屏可精简普通登录提示，但必须保留分享入口的账号限制。
  if (props.description || compact.value)
    return { title: "登录页川", description: props.description };
  return {
    title: "欢迎回来",
    description: props.inviteCode
      ? "登录后，确认是否接受团队邀请。"
      : "登录页川，继续你的写作。",
  };
});

type LoginFields = {
  name: string;
  password: string;
  code: string;
};
const setupFields = new Map<string, keyof LoginFields>([
  ["invalid_setup_code", "code"],
  ["invalid_name", "name"],
  ["name_taken", "name"],
  ["invalid_password", "password"],
]);
const { handleSubmit, resetForm, setFieldError, values, errors } =
  useForm<LoginFields>({
    initialValues: { name: "", password: "", code: "" },
  });
const { value: code, errorMessage: codeError } = useField<string>(
  "code",
  (v) => !props.setup || !!v?.trim() || "请输入初始化码",
  { validateOnValueUpdate: false },
);
const { busy, submit } = useSubmit((e) => {
  if (props.setup && e instanceof ApiError) {
    // 另一位管理员已经完成初始化。重新读取会话，避免重复提交初始化码。
    if (e.code === "already_initialized") {
      resetForm();
      initialized.value = true;
      return;
    }
    const field = setupFields.get(e.code);
    if (field) {
      setFieldError(field, e.message);
      focusInvalid("sign-in");
      return;
    }
  }
  toast.error(message(e));
});

for (const field of ["name", "password", "code"] as const) {
  watch(
    () => values[field],
    () => {
      if (errors.value[field]) setFieldError(field, undefined);
    },
  );
}

const login = handleSubmit(
  ({ name, password, code }) => {
    return submit(async (signal) => {
      const account = { name: name.trim(), password };
      const user = props.setup
        ? await sessionApi.setup(
            account,
            code.trim(),
            registrationMode.value,
            signal,
          )
        : await sessionApi.login(account, signal);
      if (signal.aborted) return;
      resetForm();
      if (props.description && user.mustChangePassword) {
        selectMode("change");
        return;
      }
      toast.success(props.setup ? "已创建管理员账号" : "登录成功");
      emit("authenticated", user);
    });
  },
  () => focusInvalid("sign-in"),
);
</script>

<template>
  <StandaloneLayout
    class="bg-linear-to-b from-login-paper to-background to-62% min-[801px]:bg-linear-to-r min-[801px]:from-27% min-[801px]:to-69%"
  >
    <header
      class="mx-auto flex w-full max-w-[100rem] shrink-0 flex-wrap items-center justify-between gap-2 px-5 max-[351px]:gap-1 max-[351px]:px-3 sm:px-9 lg:px-12"
      :class="
        compact ? 'min-h-13 py-1.5' : 'min-h-17 py-3.5 min-[801px]:min-h-21'
      "
    >
      <BrandMark />
      <div class="flex items-center gap-2 sm:gap-3">
        <Button
          v-if="demoAvailable !== false && mode === 'login'"
          variant="outline"
          size="sm"
          type="button"
          :disabled="busy || pending"
          :title="demoError || undefined"
          @click="emit('demo')"
        >
          <RefreshCw v-if="demoError" /><BookOpen v-else />{{
            demoError ? "重新加载示例" : "浏览示例文集"
          }}
        </Button>
        <ThemeMenu />
      </div>
    </header>
    <main
      class="mx-auto flex w-full min-w-0 max-w-[1260px] flex-auto items-center justify-center px-6 max-[351px]:px-4"
      :class="
        sideBySide
          ? 'gap-[5vw] pt-3.5 pb-7.5 min-[951px]:gap-[min(10vw,158px)] min-[951px]:px-[5vw] [@media(height>745px)]:pt-7 [@media(height>745px)]:pb-17'
          : 'flex-col gap-4 pt-3 pb-9 [@media(max-height:540px)]:py-1'
      "
    >
      <div
        v-if="sideBySide || (tall && !setup)"
        aria-hidden="true"
        class="grid shrink-0 place-items-center"
        :class="sideBySide ? 'w-[min(41vw,518px)]' : 'w-[min(48vw,180px)]'"
      >
        <img
          :src="catNotebook"
          width="960"
          height="640"
          alt=""
          decoding="async"
          class="h-auto w-full min-[801px]:w-[91%]"
        />
      </div>
      <section
        v-motion:page="mode"
        class="grid w-full min-w-0 max-w-[23rem] content-start gap-8.5 [@media(min-height:660px)]:min-h-100 [@media(max-height:540px)]:gap-3"
        aria-labelledby="login-title"
      >
        <div
          class="grid gap-2.5"
          :class="{ 'text-center': !sideBySide }"
          aria-live="polite"
        >
          <h1
            id="login-title"
            class="text-3xl font-semibold tracking-tight [@media(max-height:540px)]:text-2xl"
          >
            {{ intro.title }}
          </h1>
          <p
            v-if="intro.description"
            id="login-description"
            class="text-sm leading-relaxed text-muted-foreground"
          >
            {{ intro.description }}
          </p>
        </div>
        <Button
          v-if="initialized"
          size="lg"
          type="button"
          @click="emit('reloadSession')"
        >
          前往登录 <ArrowRight />
        </Button>
        <Onboarding
          v-if="mode === 'register' || mode === 'recover'"
          :recover="mode === 'recover'"
          :invite-code="inviteCode"
          :invitation-only="registration === 'invite'"
          @pending="pending = $event"
          @invite="emit('invite', $event)"
          @authenticated="emit('authenticated', $event)"
          @back="selectMode('login')"
        />
        <PasswordForm
          v-else-if="mode === 'change'"
          @changed="emit('authenticated', $event)"
        />
        <form
          v-else
          id="sign-in"
          novalidate
          :aria-describedby="
            intro.description ? 'login-description' : undefined
          "
          :aria-busy="busy"
          class="grid gap-3 [@media(max-height:540px)]:gap-1"
          @submit.prevent="login"
        >
          <FieldGroup class="gap-2 [@media(max-height:540px)]:gap-1">
            <Field v-if="setup" :data-invalid="!!codeError">
              <FieldLabel for="setup-code">初始化码</FieldLabel>
              <CredentialInput
                id="setup-code"
                name="code"
                kind="code"
                v-model="code"
                :disabled="busy"
                autocomplete="off"
                autocapitalize="none"
                spellcheck="false"
                placeholder="输入初始化码"
                required
                :aria-invalid="!!codeError"
                :aria-describedby="codeError ? 'setup-error' : 'setup-help'"
              />
              <FieldError v-if="codeError" id="setup-error">{{
                codeError
              }}</FieldError>
              <FieldDescription v-else id="setup-help"
                >在项目目录运行
                <code>make setup-code</code> 获取。</FieldDescription
              >
            </Field>
            <CredentialsFields
              prefix="login"
              with-icons
              :creating="setup"
              :disabled="busy"
            />
            <RegistrationSelect
              v-if="setup"
              v-model="registrationMode"
              :disabled="busy"
            />
          </FieldGroup>
          <div class="grid gap-5 [@media(max-height:540px)]:gap-3">
            <Button type="submit" size="lg" class="w-full" :disabled="busy">
              <template v-if="busy"
                ><Spinner aria-hidden="true" />{{
                  setup ? "正在创建…" : "正在登录…"
                }}</template
              >
              <template v-else
                >{{ setup ? "创建管理员并进入" : "登录"
                }}<ArrowRight data-icon="inline-end"
              /></template>
            </Button>
            <div
              v-if="!setup"
              class="flex flex-wrap items-center justify-between gap-1"
            >
              <Button
                v-if="!description && registration && registration !== 'closed'"
                type="button"
                variant="link"
                class="px-0"
                :disabled="busy"
                @click="selectMode('register')"
                >{{
                  registration === "invite" ? "使用邀请码注册" : "立即注册"
                }}</Button
              >
              <span
                v-else-if="!description"
                class="text-sm text-muted-foreground"
                >请联系平台管理员开通账号</span
              >
              <Button
                type="button"
                variant="link"
                class="px-0"
                :disabled="busy"
                @click="selectMode('recover')"
                >忘记密码？</Button
              >
            </div>
          </div>
        </form>
      </section>
    </main>
    <div class="shrink-0" :class="compact ? '' : 'py-1.5 min-[801px]:py-3'">
      <BrandFooter />
    </div>
  </StandaloneLayout>
</template>
