<script setup lang="ts">
import ActionLabel from "@/components/ActionLabel.vue";
import { vMotion } from "@/lib/motion";
import PageSkeleton from "@/components/PageSkeleton.vue";
import DialogBody from "@/components/DialogBody.vue";
import DialogLayout from "@/components/DialogLayout.vue";
import { computed, onScopeDispose, ref, shallowRef, watch } from "vue";
import {
  ArrowLeft,
  BookOpen,
  Download,
  FileArchive,
  FileClock,
  TriangleAlert,
} from "@lucide/vue";
import { toast } from "@/lib/feedback";
import { ApiError, message, type Book } from "@/api";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  Empty,
  EmptyHeader,
  EmptyDescription,
  EmptyTitle,
} from "@/components/ui/empty";
import { Field, FieldDescription, FieldLabel } from "@/components/ui/field";
import OptionSelect from "@/components/OptionSelect.vue";
import { SelectItem } from "@/components/ui/select";
import { Spinner } from "@/components/ui/spinner";
import IconButton from "@/components/IconButton.vue";
import LoadError from "@/components/LoadError.vue";
import { transferApi, saveFile } from "./api";
import { canExport, type Scope, type Report } from "./model";
import ReportActions from "./ReportActions.vue";
import MigrationReport from "./MigrationReport.vue";

const props = defineProps<{ book: Book; stale?: boolean }>();
const emit = defineEmits<{ refresh: [] }>();
const opened = defineModel<boolean>("open", { required: true });
const scope = ref<Scope>("published");
const history = ref(false);
const report = shallowRef<Report | null>();
const pending = ref(false);
const reportError = ref("");
const latest = computed(() => canExport(props.book, "latest"));
let request: AbortController | undefined;
function reset() {
  request?.abort();
  history.value = pending.value = false;
  reportError.value = "";
  report.value = undefined;
}
function denied() {
  reset();
  opened.value = false;
  toast.error("文集权限已变化，请重新打开文集。");
  emit("refresh");
}
watch(
  [() => props.book.id, () => props.book.role, () => props.book.deleted],
  () => {
    if (opened.value) denied();
  },
);
watch(opened, (show) => {
  if (show) {
    reset();
    scope.value = "published";
  } else request?.abort();
});
watch(
  () => props.stale,
  (stale) => {
    if (!stale || !pending.value) return;
    // 列表失效时不交付刚返回的压缩包，恢复后由用户重新发起下载。
    request?.abort();
    pending.value = false;
    // 文集列表刷新失败已由工作台统一提示，报告区域只保留重新读取的入口。
    if (history.value) reportError.value = "报告读取中断，请重新加载。";
  },
);
onScopeDispose(() => request?.abort());
async function read(showHistory: boolean) {
  const book = props.book;
  if (
    !opened.value ||
    props.stale ||
    pending.value ||
    (showHistory ? book.role !== "owner" : !canExport(book, scope.value))
  )
    return;
  reportError.value = "";
  history.value = showHistory;
  request = new AbortController();
  const { signal } = request;
  pending.value = true;
  try {
    if (showHistory) {
      const response = await transferApi.report(book.id, signal);
      if (!signal.aborted) report.value = response.report;
    } else {
      const bundle = await transferApi.bundle(book.id, scope.value, signal);
      if (signal.aborted) return;
      saveFile(bundle, book.name + ".zip");
      opened.value = false;
      toast.success("文集已打包，正在下载。");
    }
  } catch (e) {
    if (signal.aborted) return;
    if (e instanceof ApiError && [401, 403, 404].includes(e.status))
      return denied();
    if (showHistory) reportError.value = message(e);
    else toast.error(message(e));
  } finally {
    if (!signal.aborted) pending.value = false;
  }
}
</script>
<template>
  <Dialog v-model:open="opened">
    <DialogLayout size="panel" @close-auto-focus="!opened && reset()">
      <DialogHeader class="min-w-0 shrink-0 pr-5 text-left">
        <DialogTitle class="flex min-h-8 items-center gap-2">
          <IconButton v-if="history" label="返回导出文集" @click="reset"
            ><ArrowLeft
          /></IconButton>
          <FileArchive v-else class="size-5" />
          {{ history ? "迁移报告" : "导出文集" }}
        </DialogTitle>
        <DialogDescription class="truncate" :title="book.name">{{
          book.name
        }}</DialogDescription>
      </DialogHeader>
      <Button v-if="stale" size="sm" variant="outline" @click="emit('refresh')"
        >重新加载文集列表</Button
      >
      <MigrationReport
        v-if="history && report && !pending && !reportError"
        :report="report"
      />
      <DialogBody v-else class="flex-1"
        ><div v-motion:layout.change="history" class="grid min-w-0 gap-4 p-1">
          <template v-if="history">
            <PageSkeleton v-if="pending" label="正在读取迁移报告…" />
            <LoadError
              v-else-if="reportError"
              :error="reportError"
              :loading="stale"
              @retry="read(true)"
            />
            <Empty v-else-if="report === null">
              <EmptyHeader
                ><EmptyTitle>没有可查看的迁移报告</EmptyTitle>
                <EmptyDescription
                  >仅可查看自己导入且目前仍拥有的文集报告和原文件。</EmptyDescription
                ></EmptyHeader
              >
            </Empty>
          </template>
          <template v-else>
            <Field v-if="latest">
              <FieldLabel for="export-scope">导出版本</FieldLabel>
              <OptionSelect
                id="export-scope"
                :model-value="scope"
                :disabled="pending"
                @update:model-value="scope = $event as Scope"
              >
                <SelectItem value="published">仅已发布版本</SelectItem>
                <SelectItem value="latest">最新版本（含草稿）</SelectItem>
              </OptionSelect>
              <FieldDescription v-if="scope === 'published'"
                >仅导出已有发布版的文档，不包含未发布的修改。</FieldDescription
              >
              <FieldDescription v-else
                >每篇文档取最新保存的版本，包括尚未发布的文档。</FieldDescription
              >
            </Field>
            <Alert>
              <TriangleAlert v-if="scope === 'latest'" /><BookOpen v-else />
              <AlertTitle>{{
                scope === "latest"
                  ? "压缩包会包含未发布内容，请妥善保管"
                  : "导出已发布文档"
              }}</AlertTitle>
              <AlertDescription>
                ZIP 包含 Markdown
                文件、目录清单和正文引用的图片与附件，可重新导入页川。回收站、历史版本及成员权限不会随包导出。
              </AlertDescription>
            </Alert>
          </template>
        </div></DialogBody
      >
      <DialogFooter class="shrink-0 flex-wrap">
        <template v-if="history">
          <ReportActions
            v-if="report"
            :id="book.id"
            :active="opened && !stale"
            class="sm:mr-auto"
            @denied="denied"
          />
          <Button variant="outline" @click="opened = false">关闭</Button>
        </template>
        <template v-else>
          <Button
            v-if="book.role === 'owner'"
            variant="ghost"
            class="sm:mr-auto"
            :disabled="pending || stale"
            @click="read(true)"
            ><FileClock />迁移报告</Button
          >
          <Button variant="outline" @click="opened = false">取消</Button>
          <Button :disabled="pending || stale" @click="read(false)">
            <Spinner v-if="pending" /><Download v-else /><ActionLabel
              :busy="!!pending"
              label="下载 ZIP"
              busy-label="正在打包…"
            />
          </Button>
        </template>
      </DialogFooter>
    </DialogLayout>
  </Dialog>
</template>
