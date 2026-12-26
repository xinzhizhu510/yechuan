<script setup lang="ts">
import ActionLabel from "@/components/ActionLabel.vue";
import { shallowRef, watch } from "vue";
import DialogBody from "@/components/DialogBody.vue";
import DialogLayout from "@/components/DialogLayout.vue";
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";
import { driverNames, type StorageDriver } from "../storage";
import { bytes, direction, type Confirmation } from "./model";

const props = defineProps<{
  input?: Confirmation;
  writing: boolean;
  driver?: StorageDriver;
}>();
const emit = defineEmits<{ dismiss: []; confirm: [] }>();
const item = shallowRef<Confirmation>();
watch(
  () => props.input,
  (value) => {
    if (value) item.value = value;
  },
  { immediate: true },
);
const titles = {
  start: "开始全站迁移",
  cancel: "取消迁移任务",
  retry: "重试失败项",
};
</script>

<template>
  <AlertDialog
    :open="!!input"
    @update:open="!$event && !writing && emit('dismiss')"
  >
    <DialogLayout confirmation @close-auto-focus="!input && (item = undefined)">
      <template v-if="item">
        <AlertDialogHeader>
          <AlertDialogTitle>{{ titles[item.action] }}？</AlertDialogTitle>
          <AlertDialogDescription v-if="item.action === 'cancel'">
            {{ direction(item.job) }} · 已成功
            {{ item.job.succeeded }} 个，未处理 {{ item.job.remaining }} 个。
          </AlertDialogDescription>
          <AlertDialogDescription v-else-if="item.action === 'retry'">
            {{ direction(item.preview) }} · 将重新检查原任务的
            {{ item.job.failed }} 个失败项。
          </AlertDialogDescription>
          <AlertDialogDescription v-else>
            {{ direction(item.preview) }} · 预计
            {{ item.preview.totalFiles }} 个文件，共
            {{ bytes(item.preview.totalBytes) }}。
          </AlertDialogDescription>
        </AlertDialogHeader>
        <DialogBody>
          <div class="grid gap-3 text-sm">
            <p v-if="item.action !== 'start'" class="wrap-anywhere">
              原任务 ID <code class="select-all">{{ item.job.id }}</code>
            </p>
            <p v-if="item.action === 'cancel'">
              取消只停止后续文件。正在处理的文件可能继续完成，已成功的文件会留在目标位置。
            </p>
            <template v-else>
              <p v-if="item.action === 'retry'">
                仅为仍在原位置的失败项创建新任务。已成功、未处理和新上传的文件不在此次重试范围内。
              </p>
              <p v-else>
                按启动时的全站存量逐个迁移，包括历史版本、回收站、未引用的图片和附件，以及导入原件。实际数量以任务创建时为准。
              </p>
              <p>
                {{
                  item.preview.target === "mysql"
                    ? "迁回 MySQL 后，COS 原件仍会保留，可能继续产生存储费用。"
                    : "写入 COS 并校验成功后，将清除 MySQL 中对应的文件内容。请确认已完成备份。"
                }}
              </p>
              <p v-if="driver">
                新上传文件仍写入{{
                  driverNames[driver]
                }}。如需更改，请先返回文件存储单独保存设置。
              </p>
              <p>取消只能停止后续文件，已成功的文件不会回退。</p>
            </template>
          </div>
        </DialogBody>
        <AlertDialogFooter>
          <AlertDialogCancel :disabled="writing">{{
            item.action === "cancel" ? "继续迁移" : "返回"
          }}</AlertDialogCancel>
          <Button
            :variant="item.action === 'cancel' ? 'destructive' : 'default'"
            :disabled="writing"
            @click="emit('confirm')"
            ><ActionLabel
              :busy="!!writing"
              busy-label="正在提交…"
              :label="titles[item.action]"
          /></Button>
        </AlertDialogFooter>
      </template>
    </DialogLayout>
  </AlertDialog>
</template>
