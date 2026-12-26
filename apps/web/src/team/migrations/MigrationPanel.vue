<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { ArrowLeft, RefreshCw } from "@lucide/vue";
import DialogBody from "@/components/DialogBody.vue";
import FormError from "@/components/FormError.vue";
import IconButton from "@/components/IconButton.vue";
import LoadError from "@/components/LoadError.vue";
import { Button } from "@/components/ui/button";
import {
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "@/components/ui/dialog";
import OptionSelect from "@/components/OptionSelect.vue";
import { SelectItem } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import PageSkeleton from "@/components/PageSkeleton.vue";
import { vMotion } from "@/lib/motion";
import { driverNames } from "../storage";
import type { useStorage } from "../useStorage";
import { bytes, percent, statusLabel } from "./model";
import JobDetail from "./JobDetail.vue";
import JobTable from "./JobTable.vue";
import type { MigrationState } from "./useMigrations";

const props = defineProps<{
  id: string;
  state: MigrationState;
  storage: ReturnType<typeof useStorage>;
}>();
const emit = defineEmits<{ navigate: [id?: string] }>();
const { saved, problem, stale, pending, read } = props.storage;
const {
  history,
  source,
  preview,
  previewError,
  activeId,
  job,
  jobError,
  loading,
  checking,
  writing,
  startAllowed,
  uncertain,
  conflict,
  canAcknowledge,
  check,
  ask,
  refresh,
  readJob,
} = props.state;
const table = ref<InstanceType<typeof JobTable>>();
const header = ref<HTMLElement>();
onMounted(() => header.value?.focus());
const selected = computed(() =>
  props.id && props.id === job.value?.id ? job.value : undefined,
);
function choose(value: unknown) {
  if (
    (value !== "mysql" && value !== "cos") ||
    value === source.value ||
    writing.value
  )
    return;
  source.value = value;
  void check();
}
watch(
  () => props.id,
  (id) => {
    header.value?.focus();
    if (!id) void table.value?.restoreFocus();
  },
  { flush: "post" },
);
</script>

<template>
  <DialogHeader class="pr-6 text-left">
    <div ref="header" class="flex min-w-0 items-center gap-2" tabindex="-1">
      <IconButton
        :label="id ? '返回迁移列表' : '返回文件存储'"
        :disabled="writing"
        @click="emit('navigate', id ? '' : undefined)"
        ><ArrowLeft
      /></IconButton>
      <DialogTitle class="truncate">{{
        id ? "迁移详情" : "存量文件迁移"
      }}</DialogTitle>
      <IconButton
        class="ml-auto"
        label="刷新迁移数据"
        :disabled="writing || checking || !!pending"
        @click="refresh"
        ><RefreshCw
      /></IconButton>
    </div>
    <DialogDescription class="[@media(max-height:540px)]:sr-only">
      <template v-if="saved"
        >新文件默认写入{{
          driverNames[saved.driver]
        }}，迁移只使用已保存的配置。</template
      >
      <template v-else>查看全站图片、附件和导入原件的迁移情况。</template>
    </DialogDescription>
  </DialogHeader>
  <DialogBody
    v-if="
      uncertain ||
      conflict ||
      (!saved && problem) ||
      stale ||
      (id && previewError) ||
      (job && jobError)
    "
    class="max-h-[26dvh] shrink-0"
  >
    <FormError kind="conflict" v-if="conflict" :message="conflict" />
    <div v-if="uncertain" class="grid gap-2">
      <FormError kind="review" :message="uncertain" />
      <Button
        class="justify-self-start"
        variant="outline"
        size="sm"
        :disabled="!canAcknowledge"
        @click="uncertain = ''"
        >已核对任务记录</Button
      >
    </div>
    <LoadError
      v-if="!saved && problem"
      :error="problem"
      :loading="!!pending"
      @retry="read"
    />
    <template v-else-if="stale">
      <FormError kind="review" :message="problem" />
      <Button variant="outline" size="sm" :disabled="!!pending" @click="read"
        >重新加载存储配置</Button
      >
    </template>
    <LoadError
      v-if="id && !preview && previewError"
      :error="previewError"
      :loading="checking"
      @retry="check()"
    />
    <Button
      v-else-if="id && previewError"
      variant="outline"
      size="sm"
      :disabled="checking"
      @click="check()"
      >重新加载预览</Button
    >
    <Button
      v-if="job && jobError"
      size="sm"
      variant="outline"
      :disabled="loading"
      :title="jobError"
      @click="readJob"
      >重新加载进度</Button
    >
  </DialogBody>
  <div
    v-if="activeId && activeId !== id"
    class="flex shrink-0 flex-wrap items-center gap-2 text-sm"
  >
    <span v-if="job && job.id === activeId"
      >{{ statusLabel[job.status] }} · 已处理 {{ percent(job) }}%</span
    >
    <span v-else>已有迁移任务正在执行</span>
    <Button
      variant="outline"
      size="sm"
      :disabled="writing"
      @click="emit('navigate', activeId)"
      >查看进度</Button
    >
  </div>
  <div
    v-show="!id"
    v-motion:layout="!id"
    class="flex min-h-0 min-w-0 flex-1 flex-col gap-3"
  >
    <DialogBody class="max-h-[32dvh] shrink-0">
      <div class="grid gap-2 text-sm">
        <div class="flex flex-wrap items-center gap-2">
          <OptionSelect
            aria-label="迁移方向"
            :model-value="source"
            :disabled="writing"
            @update:model-value="choose"
          >
            <SelectItem value="mysql">MySQL → 腾讯云 COS</SelectItem>
            <SelectItem value="cos">腾讯云 COS → MySQL</SelectItem>
          </OptionSelect>
          <Button
            size="sm"
            class="sm:ml-auto"
            :disabled="!startAllowed"
            @click="ask('start')"
            >开始迁移</Button
          >
        </div>
        <LoadError
          v-if="!preview && previewError"
          :error="previewError"
          :loading="checking"
          @retry="check()"
        />
        <div v-else-if="!preview" role="status" class="flex items-center gap-2">
          <span class="sr-only">正在读取存量…</span
          ><Skeleton class="h-5 w-2/3" />
        </div>
        <template v-else>
          <p class="tabular-nums">
            图片及附件 {{ preview.assets }} 个，导入原件
            {{ preview.imports }} 个，共 {{ preview.totalFiles }} 个文件（{{
              bytes(preview.totalBytes)
            }}）。
          </p>
          <Button
            v-if="previewError"
            variant="outline"
            size="sm"
            class="justify-self-start"
            :disabled="checking"
            :title="previewError"
            @click="check()"
            >重新加载预览</Button
          >
          <p v-else-if="!preview.configured">
            请先返回文件存储，配置并保存腾讯云 COS。
          </p>
          <p v-else-if="!preview.totalFiles" class="text-muted-foreground">
            当前来源没有需要迁移的文件。
          </p>
        </template>
      </div>
    </DialogBody>
    <JobTable
      ref="table"
      :list="history"
      :disabled="writing"
      :live="job"
      @detail="emit('navigate', $event)"
    />
  </div>
  <template v-if="id">
    <p
      v-if="preview && !preview.configured && selected?.failed"
      class="text-sm"
    >
      请先返回文件存储，配置并保存腾讯云 COS 后再重试。
    </p>
    <JobDetail
      v-if="selected"
      :key="selected.id"
      :job="selected"
      :state="state"
      @detail="emit('navigate', $event)"
    />
    <DialogBody v-else-if="jobError"
      ><LoadError :error="jobError" :loading="loading" @retry="readJob"
    /></DialogBody>
    <PageSkeleton v-else label="正在读取任务…" />
  </template>
</template>
