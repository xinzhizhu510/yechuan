<script setup lang="ts">
import {
  computed,
  defineAsyncComponent,
  onMounted,
  onScopeDispose,
  ref,
  shallowRef,
} from "vue";
import { useEventListener, useIntervalFn } from "@vueuse/core";
import { Clock, Info } from "@lucide/vue";
import { ApiError, message, writeResultUnknown } from "@/api";
import { Button } from "@/components/ui/button";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { ScrollArea } from "@/components/ui/scroll-area";
import { Separator } from "@/components/ui/separator";
import { go, spaceURL } from "@/spaces/context";
import LoadError from "@/components/LoadError.vue";
import FormError from "@/components/FormError.vue";
import PageSkeleton from "@/components/PageSkeleton.vue";
import DraftCompare from "@/ai/DraftCompare.vue";
import { connectors } from "./api";
import type { Proposal } from "./types";

const props = defineProps<{ id: string }>();
const ImagePreview = defineAsyncComponent(
  () => import("@/components/ImagePreview.vue"),
);
const showImage = ref(false);
const gallery = shallowRef<{ src: string; alt: string }[]>([]);
function previewImage(id: string, name: string) {
  gallery.value = [
    { src: "/api/connectors/review/" + props.id + "/images/" + id, alt: name },
  ];
  showImage.value = true;
}
const current = shallowRef<Proposal>(),
  loading = ref(false),
  busy = ref(false),
  error = ref(""),
  problem = ref(""),
  done = ref(""),
  now = ref(Date.now()),
  unknown = ref(false);
const remaining = computed(() =>
  current.value
    ? Math.max(
        0,
        Math.ceil(
          (Date.parse(current.value.event.expiresAt) - now.value) / 60000,
        ),
      )
    : 0,
);
const action = computed(() => current.value?.event.action);
const button = computed(() =>
  action.value === "publish"
    ? "确认发布 V" + current.value?.event.version
    : action.value === "submit"
      ? "提交 V" + current.value?.event.version + " 审核"
      : "保存为新草稿",
);
const link = computed(() => {
  const e = current.value?.event;
  return e
    ? spaceURL(e.spaceId, "#book/" + e.bookId + "/" + e.nodeId).href
    : "";
});
let controller: AbortController | undefined;
function outcome(state: string, version: number) {
  switch (state) {
    case "saved":
      return "已保存草稿 V" + version + "，发布版保持不变。";
    case "published":
      return "已发布 V" + version;
    case "submitted":
      return "V" + version + " 已提交审核，审核通过后才会发布。";
    case "rejected":
      return "已拒绝，文档保持不变。";
    default:
      return "请求已失效，请在 Codex 中重新发起。";
  }
}
async function load() {
  if (busy.value || done.value) return;
  gallery.value = [];
  controller?.abort();
  const { signal } = (controller = new AbortController());
  error.value = "";
  loading.value = true;
  try {
    const result = await connectors.review(props.id, signal);
    if (signal.aborted) return;
    if ("outcome" in result) {
      current.value = undefined;
      done.value = outcome(result.outcome, result.version);
      return;
    }
    problem.value = "";
    current.value = result;
    now.value = Date.now();
  } catch (e) {
    if (signal.aborted) return;
    current.value = undefined;
    error.value = message(e);
  } finally {
    if (!signal.aborted) loading.value = false;
  }
}
async function decide(decision: "accept" | "reject") {
  if (
    !current.value ||
    (decision === "accept" && current.value.latestVersion) ||
    busy.value ||
    loading.value ||
    problem.value ||
    !remaining.value
  )
    return;
  controller?.abort();
  const { signal } = (controller = new AbortController());
  busy.value = true;
  try {
    const result = await connectors.decide(props.id, decision, signal);
    if (signal.aborted) return;
    done.value = outcome(result.state, result.version);
  } catch (e) {
    if (signal.aborted) return;
    if (
      e instanceof ApiError &&
      ["request_expired", "version_conflict", "audience_changed"].includes(
        e.code,
      )
    ) {
      busy.value = false;
      await load();
      return;
    }
    if (e instanceof ApiError && [401, 403, 404].includes(e.status)) {
      current.value = undefined;
      error.value = message(e);
      return;
    }
    unknown.value = writeResultUnknown(e);
    problem.value = unknown.value
      ? "结果暂时未知，请先在调用记录中核对，避免重复提交。"
      : message(e);
  } finally {
    if (!signal.aborted) busy.value = false;
  }
}
onMounted(load);
onScopeDispose(() => controller?.abort());
useIntervalFn(() => {
  now.value = Date.now();
  if (current.value && !remaining.value && !done.value && !busy.value) {
    current.value = undefined;
    error.value = "请求已过期，请在 Codex 中重新发起。";
  }
}, 1000);
useEventListener(document, "visibilitychange", () => {
  if (document.hidden && !busy.value && !done.value) {
    controller?.abort();
    current.value = undefined;
    gallery.value = [];
  } else if (!document.hidden) {
    if (unknown.value) go("#account/connectors/events");
    else void load();
  }
});
</script>
<template>
  <LoadError
    v-if="error"
    title="无法核对本次请求"
    :error="error"
    :loading="loading"
    @retry="load"
  />
  <div v-else-if="done" class="m-auto grid justify-items-center gap-4">
    <h2 class="text-lg font-semibold">{{ done }}</h2>
    <Button v-if="link" as-child><a :href="link">打开文档</a></Button>
    <Button v-else variant="outline" @click="go('#account/connectors/events')"
      >查看调用记录</Button
    >
  </div>
  <template v-else-if="current">
    <ScrollArea fit-content class="max-h-[30dvh] shrink-0">
      <div class="grid gap-2">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h2 class="text-xl font-semibold wrap-anywhere">
            {{ current.title }} · V{{ current.event.version }}
          </h2>
          <span class="flex items-center gap-1 text-sm text-muted-foreground"
            ><Clock class="size-4" />剩余 {{ remaining }} 分钟</span
          >
        </div>
        <p class="text-sm text-muted-foreground wrap-anywhere">
          {{ current.path }} · {{ current.event.connection }} ·
          {{ current.published ? "已发布 V" + current.published : "尚未发布" }}
        </p>
        <div v-if="current.assets?.length" class="grid gap-1 text-sm">
          <p>
            附件引用变化
            {{ current.assets.length }} 处，请自行检查图片中的敏感信息。
          </p>
          <div
            v-for="file in current.assets"
            :key="file.id"
            class="flex flex-wrap items-center gap-2"
          >
            <span class="wrap-anywhere"
              >{{ file.added ? "新增" : "移除" }} · {{ file.name }}</span
            >
            <Button
              v-if="file.image"
              variant="link"
              size="sm"
              @click="previewImage(file.id, file.name)"
              >预览图片</Button
            >
          </div>
        </div>
        <Alert v-if="current.latestVersion">
          <Info /><AlertDescription>
            草稿已从 V{{ current.event.version }} 更新到 V{{
              current.latestVersion
            }}。下方对比最新草稿和原建议，本次未保存。请按最新版本重新发起修改。
          </AlertDescription>
        </Alert>
        <Alert v-else-if="action !== 'update'"
          ><Info /><AlertDescription>
            {{
              action === "submit"
                ? "审核通过后才会发布。"
                : "确认后，文集阅读者即可查看本版。"
            }}
            {{
              current.shares
                ? "发布将同步更新 " +
                  current.bookShares +
                  " 个整本文集分享和 " +
                  (current.shares - current.bookShares) +
                  " 个单篇分享，其中 " +
                  current.publicShares +
                  " 个公开。"
                : "没有生效中的跟随分享。"
            }}固定版本分享不变。
          </AlertDescription></Alert
        >
      </div>
    </ScrollArea>
    <ImagePreview
      v-if="gallery.length"
      v-model:open="showImage"
      :images="gallery"
      :initial="0"
      @closed="gallery = []"
    />
    <DraftCompare
      :before="{ title: current.beforeTitle, body: current.beforeBody }"
      :after="{ title: current.title, body: current.body }"
      :redaction-count="current.event.redactions"
      navigate
      :publication="action !== 'update'"
    />
    <Separator />
    <div class="grid shrink-0 gap-2">
      <FormError v-if="problem" kind="review" :message="problem" />
      <p
        v-else-if="action === 'update' && !current.latestVersion"
        class="text-sm text-muted-foreground"
      >
        仅生成新的共享草稿，文集编辑成员可见。已发布版本保持不变。
      </p>
      <div class="flex flex-wrap gap-2">
        <template v-if="!problem">
          <Button v-if="current.latestVersion" as-child
            ><a :href="link">查看最新草稿</a></Button
          >
          <Button
            v-else
            :disabled="busy || loading || !remaining"
            @click="decide('accept')"
            >{{ button }}</Button
          >
          <Button
            variant="outline"
            :disabled="busy || loading"
            @click="decide('reject')"
            >{{
              current.latestVersion
                ? "放弃建议"
                : action === "update"
                  ? "拒绝修改"
                  : "拒绝请求"
            }}</Button
          >
        </template>
        <Button v-else-if="unknown" @click="go('#account/connectors/events')"
          >核对调用记录</Button
        >
        <Button v-else as-child><a :href="link">查看最新草稿</a></Button>
        <Button
          variant="ghost"
          :disabled="busy"
          @click="go('#account/connectors/pending')"
          >稍后处理</Button
        >
      </div>
    </div>
  </template>
  <PageSkeleton v-else label="正在核对版本与授权" />
</template>
