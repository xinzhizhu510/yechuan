<script setup lang="ts">
import { ref } from "vue";
import DialogBody from "@/components/DialogBody.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { Button } from "@/components/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import {
  active,
  bytes,
  canCancel,
  direction,
  percent,
  statusLabel,
  statusTone,
  timestamp,
  type Job,
} from "./model";
import type { MigrationState } from "./useMigrations";
import FailureTable from "./FailureTable.vue";

const props = defineProps<{ job: Job; state: MigrationState }>();
const emit = defineEmits<{ detail: [id: string] }>();
const { failures, writing, retryAllowed, cancelAllowed, ask, checking } =
  props.state;
const tab = ref("overview");
</script>

<template>
  <div class="flex shrink-0 flex-wrap items-center gap-2 text-sm">
    <h3 class="font-medium">{{ direction(job) }}</h3>
    <StatusBadge :tone="statusTone[job.status]">{{
      statusLabel[job.status]
    }}</StatusBadge>
    <span class="tabular-nums"
      >已处理 {{ job.succeeded + job.failed }} / {{ job.totalFiles }}（{{
        percent(job)
      }}%）</span
    >
    <Button
      v-if="canCancel(job)"
      variant="outline"
      size="sm"
      class="ml-auto"
      :disabled="!cancelAllowed"
      @click="ask('cancel')"
      >取消任务</Button
    >
    <Button
      v-else-if="!active(job) && job.failed"
      size="sm"
      class="ml-auto"
      :disabled="!retryAllowed || checking"
      @click="ask('retry')"
      >重试失败项</Button
    >
  </div>
  <Tabs v-model="tab" class="min-h-0 min-w-0 flex-1 gap-3">
    <TabsList aria-label="迁移记录" class="shrink-0">
      <TabsTrigger value="overview">任务概况</TabsTrigger>
      <TabsTrigger value="failures" :disabled="!job.failed"
        >失败明细（{{ job.failed }}）</TabsTrigger
      >
    </TabsList>
    <TabsContent value="overview" class="flex min-h-0 flex-col">
      <DialogBody>
        <div class="grid gap-4 text-sm">
          <dl class="grid grid-cols-3 gap-3 tabular-nums">
            <div>
              <dt class="text-muted-foreground">成功</dt>
              <dd class="text-xl font-semibold">{{ job.succeeded }}</dd>
            </div>
            <div>
              <dt class="text-muted-foreground">失败</dt>
              <dd class="text-xl font-semibold">{{ job.failed }}</dd>
            </div>
            <div>
              <dt class="text-muted-foreground">未处理</dt>
              <dd class="text-xl font-semibold">{{ job.remaining }}</dd>
            </div>
          </dl>
          <p v-if="job.status === 'cancelled' && job.remaining">
            要处理剩余文件，请回到列表重新预览同一方向。新任务还会包含来源中新增的文件。
          </p>
          <p v-if="active(job)" class="text-muted-foreground">
            {{
              job.status === "cancelling"
                ? "正在等待当前文件处理完成。"
                : "任务在服务端执行，关闭页面后仍会继续。"
            }}
          </p>
          <dl
            class="grid grid-cols-[auto_1fr] items-baseline gap-x-5 gap-y-3 wrap-anywhere"
          >
            <dt class="text-muted-foreground">迁移范围</dt>
            <dd>
              图片及附件 {{ job.assets }} 个，导入原件 {{ job.imports }} 个
            </dd>
            <dt class="text-muted-foreground">成功迁移</dt>
            <dd>{{ bytes(job.movedBytes) }} / {{ bytes(job.totalBytes) }}</dd>
            <dt class="text-muted-foreground">任务 ID</dt>
            <dd>
              <code class="select-all">{{ job.id }}</code>
            </dd>
            <template v-if="job.retryOf">
              <dt class="text-muted-foreground">重试来源</dt>
              <dd>
                <code class="select-all">{{ job.retryOf }}</code>
                <Button
                  size="sm"
                  variant="link"
                  :disabled="writing"
                  @click="emit('detail', job.retryOf)"
                  >查看原任务</Button
                >
              </dd>
            </template>
            <dt class="text-muted-foreground">操作人 ID</dt>
            <dd>
              <code class="select-all">{{ job.createdBy }}</code>
            </dd>
            <dt class="text-muted-foreground">配置版本</dt>
            <dd>{{ job.version }}</dd>
            <dt class="text-muted-foreground">创建时间</dt>
            <dd>{{ timestamp(job.createdAt) }}</dd>
            <dt class="text-muted-foreground">最近更新</dt>
            <dd>{{ timestamp(job.updatedAt) }}</dd>
            <dt v-if="job.finishedAt" class="text-muted-foreground">
              结束时间
            </dt>
            <dd v-if="job.finishedAt">{{ timestamp(job.finishedAt) }}</dd>
          </dl>
        </div>
      </DialogBody>
    </TabsContent>
    <TabsContent value="failures" class="flex min-h-0 flex-col">
      <FailureTable :list="failures" :disabled="writing" />
    </TabsContent>
  </Tabs>
</template>
