<script setup lang="ts">
import DocumentTabs from "@/components/DocumentTabs.vue";
import { computed, nextTick, onMounted, ref } from "vue";
import { CodeXml, Eye, FileDown } from "@lucide/vue";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "@/components/ui/breadcrumb";
import DocumentSurface from "@/components/DocumentSurface.vue";
import { Separator } from "@/components/ui/separator";
import WorkspaceLayout from "@/components/WorkspaceLayout.vue";
import { useOutlinePreference } from "@/composables/useWorkspacePreferences";
import { useTabPosition } from "@/editor/useTabPosition";
import { Tabs, TabsContent } from "@/components/ui/tabs";

import DocumentNav from "@/components/DocumentNav.vue";
import IconButton from "@/components/IconButton.vue";
import StatusBar from "@/components/StatusBar.vue";
import { render, type Article } from "@/workspace";

const props = defineProps<{ docs: Article[] }>();
const selected = ref(
  props.docs.find((d) => d.id === "component") ?? props.docs[0],
);
const tabs = ref([
  ...new Set([props.docs[0], selected.value, props.docs.at(-1)!]),
]);
const outline = useOutlinePreference();
const { position } = useTabPosition(
  () => selected.value.id,
  () => tabs.value,
);
const zoom = ref(100);
const tabBar = ref<InstanceType<typeof DocumentTabs>>();
const content = computed(() => render(selected.value.body));

function revealTab(focus = false) {
  tabBar.value?.reveal(focus);
}
onMounted(() => revealTab());

function open(doc: Article, focusTab = false) {
  if (!tabs.value.some((d) => d.id === doc.id)) tabs.value.push(doc);
  selected.value = doc;

  nextTick(() => revealTab(focusTab));
}
function selectTab(id: string | number) {
  const doc = tabs.value.find((d) => d.id === id);
  if (doc) open(doc);
}
function close(id: string) {
  const doc = tabs.value.find((d) => d.id === id);
  if (!doc) return;
  if (tabs.value.length < 2) return;
  const index = tabs.value.findIndex((d) => d.id === doc.id);
  tabs.value.splice(index, 1);
  if (selected.value.id === doc.id) open(tabs.value[Math.max(index - 1, 0)]);
  nextTick(() => revealTab(true));
}
function download() {
  const link = document.createElement("a");
  link.href = URL.createObjectURL(
    new Blob([selected.value.body], { type: "text/markdown;charset=utf-8" }),
  );
  link.download = selected.value.title + ".md";
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 1000);
}
</script>
<template>
  <WorkspaceLayout>
    <template #sidebar>
      <DocumentNav :docs="docs" :selected="selected" @open="open" />
    </template>
    <Tabs
      :model-value="selected.id"
      @update:model-value="selectTab"
      class="min-h-0 flex-1 gap-0"
    >
      <DocumentTabs ref="tabBar" :tabs="tabs" @close="close" />
      <Separator />
      <TabsContent
        :key="selected.id"
        :value="selected.id"
        class="flex min-h-0 flex-col"
      >
        <header class="flex items-center gap-1 p-2 md:gap-2 md:px-4">
          <Breadcrumb class="mr-auto min-w-0">
            <BreadcrumbList class="flex-nowrap">
              <BreadcrumbItem class="shrink-0 max-md:hidden"
                >前端开发</BreadcrumbItem
              >
              <BreadcrumbSeparator class="max-md:hidden" />
              <BreadcrumbItem class="shrink-0 max-md:hidden">{{
                selected.section
              }}</BreadcrumbItem>
              <BreadcrumbSeparator class="max-md:hidden" />
              <BreadcrumbItem class="min-w-0"
                ><BreadcrumbPage class="truncate">{{
                  selected.title
                }}</BreadcrumbPage></BreadcrumbItem
              >
            </BreadcrumbList>
          </Breadcrumb>
          <Badge variant="secondary" class="max-[385px]:hidden">只读示例</Badge>
          <Button @click="position.source = !position.source">
            <Eye v-if="position.source" data-icon="inline-start" /><CodeXml
              v-else
              data-icon="inline-start"
            />{{ position.source ? "预览" : "源码" }}
          </Button>
          <IconButton label="下载 Markdown" @click="download"
            ><FileDown
          /></IconButton>
        </header>
        <Separator />
        <DocumentSurface
          :title="selected.title"
          :body="selected.body"
          :content="content"
          :zoom="zoom"
          :outline="outline"
          :position="position"
          :source="position.source"
          @preview="position.source = false"
        />
      </TabsContent>
    </Tabs>
    <StatusBar :words="content.words" v-model="zoom" />
  </WorkspaceLayout>
</template>
