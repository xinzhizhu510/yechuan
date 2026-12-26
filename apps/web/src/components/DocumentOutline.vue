<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { createReusableTemplate } from "@vueuse/core";
import { ListTree } from "@lucide/vue";
import {
  SidebarGroup,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuItem,
  SidebarMenuButton,
} from "@/components/ui/sidebar";
import { Tabs, TabsList, TabsTrigger, TabsContent } from "@/components/ui/tabs";
import { ScrollArea } from "@/components/ui/scroll-area";
import { Empty, EmptyDescription } from "@/components/ui/empty";
import type { Heading } from "@/workspace";
const props = defineProps<{
  headings: Heading[];
  properties?: Record<string, string>;
  active?: string;
  mobile?: boolean;
}>();
defineEmits<{ jump: [item: Heading] }>();
const indent = ["", "pl-3", "pl-6", "pl-9", "pl-12", "pl-15"] as const;
// 章节从二级或三级标题开始时，首层仍与侧栏左边缘对齐。
const firstLevel = computed(() =>
  props.headings.reduce((min, h) => Math.min(min, h.level), 6),
);
const [DefineOutline, OutlineList] = createReusableTemplate();
const tab = ref("outline");
const commentsUsed = ref(false);
// 首次点击时再加载评论。切回大纲查找上下文时，保留同篇文档尚未发出的文字。
watch(tab, (value) => {
  if (value === "comments") commentsUsed.value = true;
});
</script>
<template>
  <aside class="flex min-h-0 min-w-0 flex-1 flex-col">
    <DefineOutline>
      <ScrollArea
        viewport-label="大纲列表"
        class="min-h-0 flex-1 overflow-hidden [&>[data-slot=scroll-area-viewport]]:overscroll-contain"
      >
        <SidebarGroup role="navigation" aria-label="文档大纲">
          <SidebarGroupLabel v-if="!mobile && !properties" class="gap-2"
            ><ListTree />文档大纲</SidebarGroupLabel
          >
          <SidebarMenu v-if="headings.length">
            <SidebarMenuItem
              v-for="h in headings"
              :key="h.id"
              :class="indent[h.level - firstLevel]"
              ><SidebarMenuButton
                :is-active="active === h.id"
                :aria-current="active === h.id ? 'location' : undefined"
                @click="$emit('jump', h)"
                ><span :title="h.label">{{ h.label }}</span></SidebarMenuButton
              ></SidebarMenuItem
            >
          </SidebarMenu>
          <Empty v-else
            ><EmptyDescription>添加标题后显示大纲</EmptyDescription></Empty
          >
        </SidebarGroup>
      </ScrollArea>
    </DefineOutline>
    <Tabs
      v-if="properties"
      :unmount-on-hide="false"
      :model-value="tab"
      @update:model-value="tab = String($event)"
      class="min-h-0 flex-1"
    >
      <TabsList
        class="mx-3 mt-3 w-auto shrink-0 self-stretch"
        aria-label="文档侧栏"
      >
        <TabsTrigger value="outline">大纲</TabsTrigger>
        <TabsTrigger v-if="$slots.comments" value="comments">评论</TabsTrigger>
        <TabsTrigger value="properties">属性</TabsTrigger>
      </TabsList>
      <TabsContent value="outline" class="flex min-h-0 flex-col"
        ><OutlineList
      /></TabsContent>
      <TabsContent
        v-if="$slots.comments"
        value="comments"
        class="flex min-h-0 min-w-0 flex-col"
      >
        <slot v-if="commentsUsed" name="comments" />
      </TabsContent>
      <TabsContent value="properties" class="flex min-h-0 flex-col">
        <ScrollArea
          viewport-label="文档属性"
          class="min-h-0 flex-1 overflow-hidden [&>[data-slot=scroll-area-viewport]]:overscroll-contain"
        >
          <dl class="grid gap-4 p-4 text-sm wrap-anywhere">
            <div
              v-for="(value, label) in properties"
              :key="label"
              class="grid gap-1"
            >
              <dt class="text-muted-foreground">{{ label }}</dt>
              <dd>{{ value }}</dd>
            </div>
          </dl>
        </ScrollArea>
      </TabsContent>
    </Tabs>
    <OutlineList v-else />
  </aside>
</template>
