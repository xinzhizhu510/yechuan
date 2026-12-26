<script setup lang="ts">
import DialogBody from "@/components/DialogBody.vue";
import { computed, ref } from "vue";
import {
  CheckCircle2,
  FileText,
  Folder,
  ListTree,
  Paperclip,
  TriangleAlert,
} from "@lucide/vue";
import { Badge } from "@/components/ui/badge";
import { Separator } from "@/components/ui/separator";
import { ScrollArea } from "@/components/ui/scroll-area";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import StatusBadge from "@/components/StatusBadge.vue";
import { formats, outline, type Report } from "./model";
import MigrationTree from "./MigrationTree.vue";

const tab = ref("items");
const props = defineProps<{ report: Report }>();
const rows = computed(() => outline(props.report.items));
// 导入预览不包含正式节点 ID，只有确认完成和原导入人读取的历史报告有映射。
const mappings = computed(() => props.report.items.filter((item) => item.id));
</script>
<template>
  <Tabs v-model="tab" class="min-h-0 min-w-0 flex-1 gap-3">
    <TabsList
      v-if="report.issues.length || mappings.length"
      aria-label="迁移明细"
      class="h-auto max-w-full shrink-0 flex-wrap"
    >
      <TabsTrigger value="items"><ListTree />目录结构</TabsTrigger>
      <TabsTrigger v-if="mappings.length" value="mapping">路径映射</TabsTrigger>
      <TabsTrigger v-if="report.issues.length" value="issues"
        ><TriangleAlert />待核对
        <StatusBadge tone="warning">{{
          report.issues.length
        }}</StatusBadge></TabsTrigger
      >
    </TabsList>
    <span v-else class="text-sm font-medium">目录结构</span>
    <DialogBody :key="tab" class="flex-1">
      <div class="grid min-w-0 grid-cols-1 gap-3 p-1">
        <slot />
        <div class="flex min-w-0 flex-wrap items-center gap-2">
          <Badge variant="secondary">{{ formats[report.format] }}</Badge>
          <span
            class="min-w-0 flex-1 truncate text-sm"
            :title="report.filename"
            >{{ report.filename }}</span
          >
          <span v-if="report.createdAt" class="text-xs text-muted-foreground">{{
            new Date(report.createdAt).toLocaleString("zh-CN")
          }}</span>
        </div>
        <p
          v-if="report.description"
          class="text-sm text-muted-foreground wrap-anywhere"
        >
          {{ report.description }}
        </p>
        <div class="flex flex-wrap gap-2" aria-label="导入统计">
          <Badge variant="outline"
            ><FileText />{{ report.documents }} 篇文档</Badge
          >
          <Badge variant="outline"><Folder />{{ report.folders }} 个目录</Badge>
          <Badge variant="outline"
            ><Paperclip />{{ report.assets }} 个资源</Badge
          >
          <StatusBadge v-if="!report.issues.length" tone="success"
            ><CheckCircle2 />未发现异常</StatusBadge
          >
        </div>
        <Separator />
        <TabsContent value="items" class="min-w-0" aria-label="目录结构">
          <ScrollArea orientation="horizontal" viewport-label="导入目录结构">
            <MigrationTree :rows="rows" />
          </ScrollArea>
        </TabsContent>
        <TabsContent v-if="mappings.length" value="mapping" class="min-w-0">
          <p class="mb-2 text-sm wrap-anywhere">
            导入时的文集 ID · {{ report.bookId }}
          </p>
          <ScrollArea orientation="horizontal" viewport-label="导入路径映射">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>原文件路径</TableHead>
                  <TableHead>导入后标题</TableHead>
                  <TableHead>节点 ID</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                <TableRow v-for="item in mappings" :key="item.id">
                  <TableCell class="min-w-32 whitespace-normal wrap-anywhere">{{
                    item.path || "无对应文件"
                  }}</TableCell>
                  <TableCell class="min-w-28 whitespace-normal wrap-anywhere">{{
                    item.title
                  }}</TableCell>
                  <TableCell
                    class="min-w-36 font-mono text-xs whitespace-normal wrap-anywhere"
                    >{{ item.id }}</TableCell
                  >
                </TableRow>
              </TableBody>
            </Table>
          </ScrollArea>
        </TabsContent>
        <TabsContent value="issues" class="min-w-0">
          <div
            v-for="(issue, index) in report.issues"
            :key="index"
            class="grid gap-1 py-2 text-sm wrap-anywhere"
          >
            <span class="font-medium">{{ issue.message }}</span>
            <span v-if="issue.path" class="text-xs text-muted-foreground">{{
              issue.path
            }}</span>
            <Separator v-if="index + 1 < report.issues.length" class="mt-2" />
          </div>
        </TabsContent>
        <p
          v-if="report.sha256"
          class="text-xs text-muted-foreground wrap-anywhere"
        >
          原文件 SHA-256 · {{ report.sha256 }}
        </p>
      </div>
    </DialogBody>
  </Tabs>
</template>
