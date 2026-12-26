<script setup lang="ts">
import ActionLabel from "@/components/ActionLabel.vue";
import DialogBody from "@/components/DialogBody.vue";
import DialogLayout from "@/components/DialogLayout.vue";
import { computed, nextTick, ref, watch } from "vue";
import {
  ArrowLeftRight,
  Cloud,
  Database,
  HardDrive,
  PlugZap,
  RefreshCw,
  Save,
} from "@lucide/vue";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import FormError from "@/components/FormError.vue";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@/components/ui/dialog";
import { FieldDescription } from "@/components/ui/field";
import { Spinner } from "@/components/ui/spinner";
import { Tabs, TabsList, TabsContent, TabsTrigger } from "@/components/ui/tabs";
import StatusBadge from "@/components/StatusBadge.vue";
import LoadError from "@/components/LoadError.vue";
import PageSkeleton from "@/components/PageSkeleton.vue";
import CosFields from "./CosFields.vue";
import { driverNames, storageChanged } from "./storage";
import { useStorage } from "./useStorage";
import MigrationPanel from "./migrations/MigrationPanel.vue";
import MigrationConfirm from "./migrations/MigrationConfirm.vue";
import { useMigrations } from "./migrations/useMigrations";

const props = defineProps<{ migrationId?: string }>();
const emit = defineEmits<{
  migration: [id?: string, replace?: boolean];
  recheck: [];
}>();
const opened = defineModel<boolean>("open", { required: true });
const storage = useStorage(opened, () => emit("recheck"));
const migrations = useMigrations({
  opened,
  storage,
  page: () => props.migrationId,
  navigate: (id, replace) => emit("migration", id, replace),
});
const {
  saveBlocked,
  activeId,
  confirmation,
  writing,
  confirm,
  check,
  preview,
  previewError,
  checking,
  uncertain,
} = migrations;
const view = ref(props.migrationId);
const entry = ref<HTMLDivElement>();
watch([opened, () => props.migrationId], async ([shown, id]) => {
  if (!shown) return;
  const previous = view.value;
  view.value = id;
  if (previous === id) return;
  await nextTick();
  if (id === undefined) entry.value?.querySelector("button")?.focus();
});
const {
  saved,
  form,
  pending,
  problem,
  errors,
  disabled,
  stale,
  review,
  read,
  resolve,
  submit,
  reset,
} = storage;
const fields = ref<HTMLFormElement>();
const saving = computed(() => pending.value === "save" || writing.value);
const changed = computed(
  () => saved.value && storageChanged(saved.value, form.value),
);
async function run(action: "save" | "test") {
  if (action === "save" && (!changed.value || saveBlocked.value)) return;
  await submit(action);
  if (stale.value) void check();
  await nextTick();
  fields.value
    ?.querySelector<HTMLInputElement>('input[aria-invalid="true"]')
    ?.focus();
}

function closed(event: Event) {
  if (opened.value) return;
  view.value = undefined;
  reset();
  const entry =
    document.getElementById("storage-entry") ??
    document.getElementById("hub-sidebar-toggle") ??
    document.getElementById("books-sidebar-toggle");
  if (entry) {
    event.preventDefault();
    entry.focus();
  }
}
</script>
<template>
  <Dialog :open="opened" @update:open="!saving && (opened = $event)">
    <DialogLayout
      size="workspace"
      :show-close-button="!saving"
      @close-auto-focus="closed"
    >
      <MigrationPanel
        v-if="view !== undefined"
        :id="view"
        :state="migrations"
        :storage="storage"
        @navigate="emit('migration', $event)"
      />
      <template v-else>
        <DialogHeader class="shrink-0 pr-5 text-left">
          <DialogTitle class="flex flex-wrap items-center gap-2">
            <HardDrive class="size-5" />文件存储
            <StatusBadge
              v-if="saved"
              tone="success"
              :title="
                saved.source === 'environment'
                  ? '配置来自部署环境'
                  : '配置来自管理后台'
              "
              >当前使用 {{ driverNames[saved.driver] }}</StatusBadge
            >
          </DialogTitle>
          <DialogDescription
            >切换只影响新上传的图片、附件和导入原件，已有文件保留在原处。</DialogDescription
          >
          <div ref="entry" class="flex flex-wrap items-center gap-2 text-sm">
            <Button
              variant="outline"
              size="sm"
              :disabled="!!pending || writing"
              @click="emit('migration', '')"
            >
              <ArrowLeftRight />存量文件迁移
            </Button>
            <span v-if="uncertain">请先核对迁移记录。</span>
            <span v-else-if="activeId">迁移进行中，暂不能保存设置。</span>
            <Button
              v-if="preview && previewError"
              size="sm"
              variant="outline"
              :disabled="checking"
              :title="previewError"
              @click="check()"
              >重新读取迁移状态</Button
            >
          </div>
        </DialogHeader>
        <PageSkeleton v-if="!saved && pending" label="正在读取存储配置…" />
        <DialogBody v-else-if="!saved"
          ><LoadError :error="problem" @retry="read"
        /></DialogBody>
        <template v-else>
          <Tabs v-model="form.driver" class="min-h-0 min-w-0 flex-1 gap-3">
            <TabsList aria-label="新文件存储方式" class="w-full shrink-0">
              <TabsTrigger value="mysql" :disabled="disabled"
                ><Database class="max-sm:hidden" />MySQL</TabsTrigger
              >
              <TabsTrigger value="cos" :disabled="disabled"
                ><Cloud class="max-sm:hidden" />腾讯云 COS</TabsTrigger
              >
            </TabsList>
            <DialogBody
              v-if="!preview && previewError"
              class="max-h-[24dvh] shrink-0"
            >
              <LoadError
                :error="'无法确认迁移状态，暂不能保存设置。' + previewError"
                :loading="checking"
                @retry="check()"
              />
            </DialogBody>
            <TabsContent value="mysql" class="flex min-h-0 flex-col"
              ><DialogBody>
                <Alert>
                  <Database />
                  <AlertTitle>文件保存在 MySQL 数据库</AlertTitle>
                  <AlertDescription
                    >文件随数据库一起备份和恢复。{{
                      saved.credentialsSet
                        ? "保留 COS 配置，已有云文件仍可读取。"
                        : "无需额外配置。"
                    }}</AlertDescription
                  >
                </Alert>
              </DialogBody></TabsContent
            >
            <TabsContent value="cos" class="flex min-h-0 flex-col"
              ><DialogBody>
                <form
                  id="storage-form"
                  ref="fields"
                  class="grid gap-3 p-1"
                  novalidate
                  autocomplete="off"
                  @submit.prevent="run('save')"
                >
                  <CosFields
                    v-model="form"
                    :saved="saved"
                    :errors="errors"
                    :disabled="disabled"
                  />
                  <FieldDescription
                    >请使用私有读写桶。测试和保存时会在指定目录写入、读取并删除一个临时文件。</FieldDescription
                  >
                </form>
              </DialogBody></TabsContent
            >
          </Tabs>
          <FormError kind="review" v-if="problem" :message="problem" />
          <DialogBody
            v-else-if="review && !stale"
            class="max-h-[25dvh] shrink-0"
            ><Alert>
              <RefreshCw />
              <AlertTitle>已读取最新配置，请核对后继续</AlertTitle>
              <AlertDescription class="wrap-anywhere"
                >当前使用 {{ driverNames[saved.driver]
                }}{{
                  saved.bucket
                    ? "，云端目录为 " +
                      saved.bucket +
                      "（" +
                      saved.region +
                      "）/" +
                      saved.prefix
                    : ""
                }}</AlertDescription
              >
            </Alert></DialogBody
          >
          <DialogFooter class="grid shrink-0 grid-cols-2 sm:flex">
            <template v-if="review && !stale">
              <Button variant="outline" @click="resolve(false)"
                >使用最新配置</Button
              >
              <Button @click="resolve(true)">继续编辑</Button>
            </template>
            <template v-else>
              <Button
                v-if="form.driver === 'cos' && !stale"
                variant="outline"
                class="col-span-2 sm:mr-auto"
                :disabled="disabled"
                @click="run('test')"
              >
                <Spinner v-if="pending === 'test'" /><PlugZap
                  v-else
                /><ActionLabel
                  :busy="pending === 'test'"
                  busy-label="测试中…"
                  label="测试连接"
                />
              </Button>
              <Button
                variant="outline"
                :disabled="saving"
                @click="opened = false"
                >取消</Button
              >
              <Button v-if="stale" :disabled="!!pending" @click="read"
                ><Spinner v-if="pending" /><RefreshCw v-else />重新加载</Button
              >
              <Button
                v-else
                :type="form.driver === 'cos' ? 'submit' : 'button'"
                :form="form.driver === 'cos' ? 'storage-form' : undefined"
                :disabled="disabled || !changed || saveBlocked"
                @click="form.driver === 'mysql' && run('save')"
              >
                <Spinner v-if="saving" /><Save v-else /><ActionLabel
                  :busy="saving"
                  busy-label="保存中…"
                  label="保存设置"
                />
              </Button>
            </template>
          </DialogFooter>
        </template>
      </template>
      <MigrationConfirm
        :input="confirmation"
        :driver="saved?.driver"
        :writing="writing"
        @dismiss="confirmation = undefined"
        @confirm="confirm"
      />
    </DialogLayout>
  </Dialog>
</template>
