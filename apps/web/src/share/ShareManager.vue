<script setup lang="ts">
import { vMotion } from "@/lib/motion";
import { useSpaces } from "@/spaces/context";
import { label } from "@/spaces/model";
import DialogLayout from "@/components/DialogLayout.vue";
import {
  computed,
  nextTick,
  ref,
  shallowRef,
  watch,
  onScopeDispose,
} from "vue";
import { toast } from "@/lib/feedback";
import { ArrowLeft } from "@lucide/vue";
import { ApiError, message, writeResultUnknown, type Book } from "@/api";
import IconButton from "@/components/IconButton.vue";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogTitle,
  DialogDescription,
  DialogHeader,
} from "@/components/ui/dialog";
import {
  shareApi,
  canManageShares,
  type Share,
  type ShareTarget,
  type ShareInput,
} from "./adminApi";
import AdminCreate from "./AdminCreate.vue";
import AdminList from "./AdminList.vue";
const { current: space } = useSpaces();

const props = defineProps<{ book: Book; doc?: ShareTarget; stale?: boolean }>();
const opened = defineModel<boolean>("open", { required: true });
const emit = defineEmits<{ refresh: [] }>();
const creating = ref(false),
  targetConflict = ref(""),
  busy = ref(false),
  revision = ref(0),
  listKey = ref(0),
  created = ref("");
const details = shallowRef<Share>();
const target = shallowRef<ShareTarget>();
const heading = computed(() =>
  details.value
    ? "分享详情与访问记录"
    : !creating.value
      ? "分享管理"
      : target.value
        ? "分享文档"
        : "分享整本文集",
);
let pending: AbortController | undefined;
let returnTo: HTMLElement | undefined;
watch(heading, async () => {
  if (!opened.value) return;
  if (creating.value || details.value) {
    const trigger = document.activeElement;
    returnTo =
      trigger instanceof HTMLElement && trigger.closest('[role="dialog"]')
        ? trigger
        : undefined;
    await nextTick();
    if (!opened.value) return;
    document
      .getElementById(creating.value ? "share-password" : "share-back")
      ?.focus();
  } else {
    await nextTick();
    if (!opened.value) return;
    if (returnTo?.isConnected) returnTo.focus({ preventScroll: true });
    else document.getElementById("share-refresh")?.focus();
    returnTo = undefined;
  }
});
function back() {
  creating.value = false;
  targetConflict.value = "";
  details.value = undefined;
  created.value = "";
}
function list() {
  back();
  revision.value++;
}
function create(doc?: ShareTarget) {
  target.value = doc;
  targetConflict.value = created.value = "";
  creating.value = true;
}
watch(
  opened,
  (show) => {
    if (!show) {
      pending?.abort();
      returnTo = undefined;
      return;
    }
    busy.value = false;
    list();
    if (props.doc && !props.book.archived) create(props.doc);
  },
  { immediate: true },
);
watch(
  () => [
    space.value.allowShare,
    space.value.allowExport,
    props.book.visibility,
    props.book.id,
    props.book.role,
    props.book.deleted,
    props.book.archived,
  ],
  (now, before) => {
    if (now.some((x, i) => x !== before[i])) opened.value = false;
  },
);
onScopeDispose(() => pending?.abort());
function denied() {
  opened.value = false;
  toast.error("分享管理权限已变化，请重新打开文集。");
  emit("refresh");
}
async function write(input: (ShareInput & { password: string }) | string) {
  if (
    !opened.value ||
    busy.value ||
    targetConflict.value ||
    props.stale ||
    !canManageShares(props.book)
  )
    return;
  busy.value = true;
  pending = new AbortController();
  const { signal } = pending;
  try {
    if (typeof input === "string") {
      await shareApi.revoke(props.book.id, input, signal);
      if (signal.aborted) return;
      list();
      toast.success("分享已撤销");
      emit("refresh");
    } else {
      // 防止单篇文档失效或弹层切换后扩大到整个文集。
      if (props.book.archived || input.nodeId !== (target.value?.id ?? ""))
        return;
      const result = await shareApi.create(props.book.id, input, signal);
      if (signal.aborted) return;
      list();
      // 新链接排在第一页。取消创建时保留原有分页与位置。
      listKey.value++;
      created.value = result.token;
      toast.success("分享链接已创建");
      emit("refresh");
    }
  } catch (e) {
    if (signal.aborted) return;
    if (e instanceof ApiError && (e.status === 401 || e.status === 403))
      return denied();
    if (e instanceof ApiError) {
      if (e.code === "book_not_found") return denied();
      if (
        typeof input === "string" &&
        ["share_revoked", "share_not_found"].includes(e.code)
      ) {
        // 另一管理员已完成撤销，重新读取列表，不能重复提交撤销。
        list();
        toast.error(message(e));
        return;
      }
      if (
        target.value &&
        creating.value &&
        ["share_changed", "node_not_found"].includes(e.code)
      ) {
        // 单篇分享必须由用户重新核对发布版，不能静默换成最新版本或整本文集。
        targetConflict.value = message(e) || "请关闭弹窗并核对文档发布版本。";
        emit("refresh");
        return;
      }
    }
    // 网络中断时先回列表核实，不自动重复提交。
    if (writeResultUnknown(e)) {
      if (creating.value) listKey.value++;
      list();
    }
    toast.error(message(e));
  } finally {
    if (!signal.aborted) busy.value = false;
  }
}
</script>
<template>
  <Dialog :open="opened" @update:open="!busy && (opened = $event)">
    <DialogLayout :show-close-button="!busy" size="workspace">
      <DialogHeader class="min-w-0 items-start pr-7 text-left">
        <div class="flex min-h-8 items-center gap-2">
          <IconButton
            v-if="details"
            id="share-back"
            label="返回分享管理"
            @click="back"
            ><ArrowLeft
          /></IconButton>
          <DialogTitle>{{ heading }}</DialogTitle>
        </div>
        <DialogDescription class="max-w-full truncate"
          >{{ label(space) }} ·
          {{
            details?.title ||
            (creating && target
              ? target.title + " · 已发布 v" + target.published
              : book.name)
          }}
        </DialogDescription>
      </DialogHeader>
      <Button v-if="stale" variant="outline" size="sm" @click="emit('refresh')"
        >重新加载文集列表</Button
      >
      <AdminCreate
        v-if="creating"
        :book="book"
        :doc="target"
        :stale="stale"
        :busy="busy"
        :conflict="targetConflict"
        @cancel="back"
        @submit="write"
      />
      <div
        v-if="!creating || !target"
        v-show="!creating"
        v-motion:layout.change="creating || details?.id"
        class="flex min-h-0 min-w-0 flex-1 flex-col gap-3 [@media(max-height:540px)]:gap-2"
      >
        <AdminList
          :key="listKey"
          v-model:details="details"
          :book="book"
          :busy="busy || !!stale || creating"
          :created="created"
          :revision="revision"
          @create="create()"
          @denied="denied"
          @refresh="list"
          @revoke="write"
        />
      </div>
    </DialogLayout>
  </Dialog>
</template>
