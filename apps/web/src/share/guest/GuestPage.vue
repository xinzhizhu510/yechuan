<script setup lang="ts">
import { nextTick, ref } from "vue";
import { defineAsyncPage } from "@/lib/asyncPage";
import { BookOpen, LockKeyhole, ShieldAlert } from "@lucide/vue";
import type { User } from "@/api";
import { vMotion } from "@/lib/motion";
import WorkspaceLayout from "@/components/WorkspaceLayout.vue";
import StandaloneLayout from "@/components/StandaloneLayout.vue";
import { ScrollArea } from "@/components/ui/scroll-area";
import LoadError from "@/components/LoadError.vue";
import PageSkeleton from "@/components/PageSkeleton.vue";
import WorkspaceTrigger from "@/components/WorkspaceTrigger.vue";
import {
  Card,
  CardContent,
  CardDescription,
  CardTitle,
  CardHeader,
} from "@/components/ui/card";
import { Field, FieldError, FieldLabel } from "@/components/ui/field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { Separator } from "@/components/ui/separator";
import BrandFooter from "@/components/BrandFooter.vue";
import BrandMark from "@/components/BrandMark.vue";
import GuestNavigation from "./GuestNavigation.vue";
import GuestArticle from "./GuestArticle.vue";
import { useGuest } from "./useGuest";

const Login = defineAsyncPage(() => import("@/team/Login.vue"));
const props = defineProps<{ token: string }>();
const emit = defineEmits<{ authenticated: [user: User] }>();
const password = ref("");
const {
  tree,
  doc,
  busy,
  gate,
  problem,
  articleError,
  select,
  connect,
  fail,
  selected,
} = useGuest(props.token);
function login(u: User) {
  emit("authenticated", u);
  gate.value = "retry";
  void connect();
}
async function unlock() {
  if (busy.value) return;
  const length = new TextEncoder().encode(password.value).length;
  if (!password.value.trim() || length < 6 || length > 72) {
    problem.value = "请输入 6 至 72 字节的非空访问密码。";
    document.getElementById("guest-password")?.focus();
    return;
  }
  await connect(password.value);
  if (tree.value || gate.value !== "password") password.value = "";
  else await nextTick(() => document.getElementById("guest-password")?.focus());
}
</script>
<template>
  <WorkspaceLayout v-if="tree">
    <template #sidebar>
      <GuestNavigation
        v-if="!tree.single"
        :tree="tree"
        :selected="selected"
        @select="select"
      />
    </template>
    <GuestArticle
      v-if="doc"
      :key="doc.id + '/' + doc.version"
      :tree="tree"
      :doc="doc"
      @select="select"
      @fail="fail"
      @reload="connect()"
    />
    <ScrollArea
      v-else-if="articleError"
      class="min-h-0 min-w-0 flex-1 overflow-hidden [&>[data-slot=scroll-area-viewport]]:overscroll-contain"
    >
      <div class="flex flex-col p-4">
        <WorkspaceTrigger v-if="!tree.single" label="切换分享目录" />
        <LoadError
          :error="articleError"
          :loading="busy"
          @retry="connect('', true)"
        />
      </div>
    </ScrollArea>
    <PageSkeleton
      v-else
      label="正在读取文档…"
      class="mx-auto min-h-0 flex-1 overflow-hidden"
    />
    <Separator /><BrandFooter />
  </WorkspaceLayout>
  <Login
    v-else-if="gate === 'login'"
    description="此分享仅限指定成员，请登录获邀的团队账号。"
    :setup="false"
    :demo-available="false"
    @authenticated="login"
  />
  <StandaloneLayout v-else>
    <header class="flex h-16 items-center gap-3 px-5">
      <BrandMark /><Separator orientation="vertical" class="max-h-5" /><span
        class="text-sm text-muted-foreground"
        >分享阅读</span
      >
    </header>
    <Separator />
    <main
      v-motion:layout.change="gate"
      class="grid flex-1 place-items-center p-5"
    >
      <Card v-if="gate === 'password'" class="w-full max-w-sm">
        <CardHeader>
          <CardTitle
            role="heading"
            aria-level="1"
            class="flex items-center gap-2"
            ><LockKeyhole class="size-5" />访问受保护的分享</CardTitle
          >
          <CardDescription>请输入分享者提供的访问密码。</CardDescription>
        </CardHeader>
        <CardContent>
          <form class="grid gap-2" novalidate @submit.prevent="unlock">
            <Field class="min-h-23 gap-2" :data-invalid="!!problem">
              <FieldLabel for="guest-password">访问密码</FieldLabel>
              <Input
                id="guest-password"
                type="password"
                v-model="password"
                :disabled="busy"
                maxlength="72"
                required
                autocomplete="off"
                :aria-invalid="!!problem"
                :aria-describedby="problem ? 'guest-password-error' : undefined"
                @input="problem = ''"
              />
              <FieldError v-if="problem" id="guest-password-error">{{
                problem
              }}</FieldError>
            </Field>
            <Button :disabled="busy" type="submit"
              ><BookOpen />{{ busy ? "正在验证…" : "打开分享" }}</Button
            >
          </form>
        </CardContent>
      </Card>
      <div
        v-else-if="busy || !problem"
        role="status"
        class="grid w-full max-w-sm gap-4"
      >
        <span class="sr-only">正在打开分享…</span>
        <Skeleton class="h-12" />
      </div>
      <LoadError
        v-else-if="gate === 'retry'"
        class="w-full max-w-sm"
        :error="problem"
        @retry="connect()"
      />
      <Card v-else class="w-full max-w-sm">
        <CardHeader>
          <CardTitle
            role="heading"
            aria-level="1"
            class="flex items-center gap-2"
            ><ShieldAlert class="size-5" />{{
              gate === "denied" ? "仅限指定成员访问" : "暂时无法阅读"
            }}</CardTitle
          >
          <CardDescription role="alert">{{
            gate === "denied" ? "请使用分享者指定的团队账号登录。" : problem
          }}</CardDescription>
        </CardHeader>
        <CardContent v-if="gate === 'denied'">
          <Button @click="gate = 'login'">切换账号</Button>
        </CardContent>
      </Card>
    </main>
    <Separator /><BrandFooter />
  </StandaloneLayout>
</template>
