<script setup lang="ts">
import ActionLabel from "@/components/ActionLabel.vue";
import { vMotion } from "@/lib/motion";
import { useSpaces } from "@/spaces/context";
import { label } from "@/spaces/model";
import DialogBody from "@/components/DialogBody.vue";
import DialogLayout from "@/components/DialogLayout.vue";
import { computed, ref, watch } from "vue";
import {
  BookOpen,
  CheckCircle2,
  FileArchive,
  FileText,
  Files,
  Import,
  LockKeyhole,
  Upload,
} from "@lucide/vue";
import type { Book } from "@/api";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@/components/ui/dialog";
import {
  Empty,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
  EmptyDescription,
  EmptyContent,
} from "@/components/ui/empty";
import {
  Field,
  FieldLabel,
  FieldError,
  FieldDescription,
} from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Spinner } from "@/components/ui/spinner";
import FormError from "@/components/FormError.vue";
import MigrationReport from "./MigrationReport.vue";
import { formatSize } from "./model";
import ReportActions from "./ReportActions.vue";
import { useImport } from "./useImport";
const { current: space } = useSpaces();

const props = defineProps<{ books: Book[]; stale?: boolean }>();
const emit = defineEmits<{ refresh: []; visit: [id: string] }>();
const opened = defineModel<boolean>("open", { required: true });
const {
  file,
  fileError,
  preview,
  result,
  report,
  pending,
  name,
  uncertain,
  nameError,
  question,
  choose,
  inspect,
  confirm,
  denied,
  reset,
} = useImport(
  opened,
  () => props.books,
  () => emit("refresh"),
  () => !!props.stale,
);
const fileInput = ref<InstanceType<typeof Input>>();
const saving = computed(() => pending.value === "confirm");
const nameInput = ref<InstanceType<typeof Input>>();
watch(
  nameError,
  (error) => {
    if (error && opened.value) nameInput.value?.$el.focus();
  },
  { flush: "post" },
);
function pick() {
  if (pending.value || !fileInput.value) return;
  const field = fileInput.value.$el as HTMLInputElement;
  field.value = "";
  field.click();
}
function visit() {
  if (!result.value || props.stale) return;
  opened.value = false;
  emit("visit", result.value.bookId);
}
function enter(event: KeyboardEvent) {
  if (event.isComposing || event.keyCode === 229) return;
  event.preventDefault();
  void confirm();
}
</script>
<template>
  <Dialog :open="opened" @update:open="!saving && (opened = $event)">
    <DialogLayout
      :data-space-preview="!!preview && !result"
      size="panel"
      :show-close-button="!saving"
      @close-auto-focus="!opened && reset()"
    >
      <DialogHeader class="min-w-0 shrink-0 pr-5 text-left">
        <DialogTitle class="flex items-center gap-2">
          <CheckCircle2 v-if="result" class="size-5 text-primary" /><Import
            v-else
            class="size-5"
          />
          <span class="truncate" :title="label(space)">
            {{ result ? "迁移报告" : preview ? "预览导入" : "导入文集" }} ·
            {{ label(space) }}
          </span>
        </DialogTitle>
        <DialogDescription class="wrap-anywhere">
          {{
            result
              ? "文档已保存为草稿，仅你可见。"
              : preview
                ? "核对目录和资源后再导入。预览有效期为 15 分钟。"
                : "选择 MrDoc 或页川导出的 Markdown 压缩包，也可导入普通 Markdown 文件或 ZIP 包。"
          }}
        </DialogDescription>
      </DialogHeader>
      <Button v-if="stale" size="sm" variant="outline" @click="emit('refresh')"
        >重新加载文集列表</Button
      >
      <DialogBody v-if="!report" class="flex-1"
        ><div v-motion:layout class="grid min-w-0 gap-4 p-1">
          <Field :data-invalid="!!fileError">
            <Input
              ref="fileInput"
              type="file"
              aria-label="导入文件"
              :aria-invalid="!!fileError"
              :aria-describedby="fileError ? 'import-file-error' : undefined"
              class="hidden"
              accept=".zip,.md,.markdown"
              :disabled="!!pending"
              @change="choose(($event.target as HTMLInputElement).files)"
            />
            <Empty
              class="border md:p-6"
              @drop.prevent="choose($event.dataTransfer?.files)"
              @dragover.prevent
            >
              <EmptyHeader class="min-w-0 max-w-full">
                <EmptyMedia variant="icon">
                  <Files v-if="!file" /><FileArchive
                    v-else-if="/\.zip$/i.test(file.name)"
                  /><FileText v-else />
                </EmptyMedia>
                <EmptyTitle class="max-w-full wrap-anywhere">{{
                  file?.name || "将文件拖放到这里"
                }}</EmptyTitle>
                <EmptyDescription>{{
                  file
                    ? formatSize(file.size)
                    : "支持 .zip、.md 和 .markdown，最大 32 MiB"
                }}</EmptyDescription>
              </EmptyHeader>
              <EmptyContent>
                <Button
                  variant="outline"
                  :disabled="!!pending"
                  :aria-invalid="!!fileError"
                  :aria-describedby="
                    fileError ? 'import-file-error' : undefined
                  "
                  @click="pick"
                  ><Upload />{{ file ? "更换文件" : "选择文件" }}</Button
                >
              </EmptyContent>
            </Empty>
            <FieldError v-if="fileError" id="import-file-error">{{
              fileError
            }}</FieldError>
          </Field>
          <Alert>
            <FileArchive />
            <AlertTitle>从 MrDoc 迁移</AlertTitle>
            <AlertDescription>
              <p>
                请在 MrDoc 中导出单本文集的 Markdown 压缩包，保留 mrdoc.yaml 和
                media 目录，无需解压。
              </p>
              <p>
                解压后最多 64 MiB，文档与目录合计最多 500 项。单篇正文上限 1
                MiB，单个资源上限 5 MiB。
              </p>
            </AlertDescription>
          </Alert>
        </div>
      </DialogBody>
      <MigrationReport v-else :key="report.bookId" :report="report">
        <p v-if="result" class="wrap-anywhere">「{{ result.name }}」</p>
        <Field v-if="preview" :data-invalid="!!nameError">
          <FieldLabel for="import-name">文集名称</FieldLabel>
          <Input
            id="import-name"
            ref="nameInput"
            v-model="name"
            autocomplete="off"
            required
            :disabled="saving || !!uncertain"
            :aria-invalid="!!nameError"
            :aria-describedby="
              nameError ? 'import-name-error' : 'import-name-note'
            "
            @keydown.enter="enter"
          />
          <FieldError v-if="nameError" id="import-name-error">{{
            nameError
          }}</FieldError>
          <FieldDescription
            id="import-name-note"
            class="flex items-start gap-1"
          >
            <LockKeyhole
              class="mt-0.5 size-4 shrink-0"
            />新建仅自己可见的文集，文档保存为草稿，不覆盖已有内容。
          </FieldDescription>
        </Field>
      </MigrationReport>
      <FormError kind="review" v-if="uncertain" :message="uncertain" />
      <DialogFooter class="shrink-0 flex-wrap">
        <template v-if="result">
          <ReportActions
            :id="result.bookId"
            :active="opened && !stale"
            class="sm:mr-auto"
            @denied="denied"
          />
          <Button :disabled="stale" @click="visit"><BookOpen />打开文集</Button>
        </template>
        <Button v-else-if="uncertain" @click="opened = false"
          >返回工作台</Button
        >
        <template v-else-if="preview">
          <Button variant="outline" :disabled="saving" @click="reset"
            >重新选择</Button
          >
          <Button :disabled="saving || stale" @click="confirm()"
            ><Spinner v-if="saving" /><Import v-else /><ActionLabel
              :busy="saving"
              label="确认导入"
              busy-label="正在导入…"
          /></Button>
        </template>
        <template v-else>
          <Button variant="outline" @click="opened = false">取消</Button>
          <Button
            :disabled="!!pending || stale || !file || !!fileError"
            @click="inspect"
            ><Spinner v-if="pending" /><FileText v-else /><ActionLabel
              :busy="!!pending"
              label="预览导入"
              busy-label="正在检查…"
          /></Button>
        </template>
      </DialogFooter>
      <AlertDialog v-model:open="question">
        <DialogLayout confirmation>
          <AlertDialogHeader>
            <AlertDialogTitle
              >仍有
              {{ preview?.report.issues.length }} 项需要核对</AlertDialogTitle
            >
          </AlertDialogHeader>
          <DialogBody
            ><AlertDialogDescription class="wrap-anywhere">
              请确认已查看待核对项。继续后，将在 {{ label(space) }} 的「{{
                name.trim()
              }}」中创建
              {{ preview?.report.documents }}
              篇草稿。原文件与迁移报告会一并保留。
            </AlertDialogDescription></DialogBody
          >
          <AlertDialogFooter>
            <AlertDialogCancel>返回核对</AlertDialogCancel>
            <Button :disabled="saving || stale" @click="confirm(true)"
              >继续导入</Button
            >
          </AlertDialogFooter>
        </DialogLayout>
      </AlertDialog>
    </DialogLayout>
  </Dialog>
</template>
