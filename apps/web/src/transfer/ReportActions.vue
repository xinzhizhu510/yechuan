<script setup lang="ts">
import { onScopeDispose, ref, watch } from "vue";
import { FileDown, FileJson } from "@lucide/vue";
import { toast } from "@/lib/feedback";
import { ApiError, message } from "@/api";
import { Button } from "@/components/ui/button";
import { Spinner } from "@/components/ui/spinner";
import { saveFile, saveReport, transferApi } from "./api";

import { useSpaces } from "@/spaces/context";
const { current: space } = useSpaces();
const props = defineProps<{ id: string; active: boolean }>();
const emit = defineEmits<{ denied: [] }>();
const busy = ref<"report" | "source">();
let request: AbortController | undefined;
function cancel() {
  request?.abort();
  busy.value = undefined;
}
watch(() => [props.active, props.id, space.value.allowExport], cancel);
onScopeDispose(cancel);
async function download(kind: "report" | "source") {
  if (
    !props.active ||
    busy.value ||
    (kind === "source" && !space.value.allowExport)
  )
    return;
  request = new AbortController();
  const { signal } = request;
  busy.value = kind;
  try {
    if (kind === "source") {
      const file = await transferApi.source(props.id, signal);
      if (signal.aborted) return;
      saveFile(file, "导入原文件");
    } else {
      // 即使预览仍在，也要在保存 JSON 之前核实原导入人和当前文集所有权。
      const { report } = await transferApi.report(props.id, signal);
      if (signal.aborted) return;
      if (!report) return emit("denied");
      saveReport(report);
    }
    toast.success(kind === "source" ? "正在下载原文件" : "正在下载迁移报告");
  } catch (e) {
    if (signal.aborted) return;
    if (e instanceof ApiError && [401, 403, 404].includes(e.status))
      return emit("denied");
    toast.error(message(e));
  } finally {
    if (!signal.aborted) busy.value = undefined;
  }
}
</script>
<template>
  <div class="flex flex-wrap items-center gap-2">
    <Button
      variant="outline"
      size="sm"
      :disabled="!!busy || !active"
      @click="download('report')"
    >
      <Spinner v-if="busy === 'report'" /><FileJson v-else />下载迁移报告
    </Button>
    <Button
      v-if="space.allowExport"
      variant="outline"
      size="sm"
      :disabled="!!busy || !active"
      @click="download('source')"
    >
      <Spinner v-if="busy === 'source'" /><FileDown v-else />下载原文件
    </Button>
  </div>
</template>
