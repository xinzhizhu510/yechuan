<script setup lang="ts">
import { ref } from "vue";
import { FileText, PanelRight, X } from "@lucide/vue";
import { TabsList, TabsTrigger } from "@/components/ui/tabs";
import { useOutlinePreference } from "@/composables/useWorkspacePreferences";
import { ScrollArea } from "@/components/ui/scroll-area";
import { Separator } from "@/components/ui/separator";
import IconButton from "./IconButton.vue";
import WorkspaceTrigger from "./WorkspaceTrigger.vue";
const outline = useOutlinePreference();
withDefaults(
  defineProps<{
    tabs: { id: string; title: string }[];
    fallback?: string;
    outlineAvailable?: boolean;
  }>(),
  { outlineAvailable: true },
);
defineEmits<{ close: [id: string] }>();
const root = ref<HTMLElement>();
function reveal(focus = false) {
  const active = root.value?.querySelector<HTMLElement>(
    '[role="tab"][aria-selected="true"]',
  );
  if (focus) active?.focus({ preventScroll: true });
  active?.scrollIntoView({ block: "nearest", inline: "nearest" });
}
defineExpose({ reveal });
</script>
<template>
  <div ref="root" class="flex h-13 min-w-0 shrink-0 items-center gap-2 p-2">
    <WorkspaceTrigger />
    <Separator orientation="vertical" />
    <ScrollArea
      orientation="horizontal"
      class="min-w-0 flex-1"
      :viewport-tabindex="-1"
    >
      <TabsList v-if="tabs.length" aria-label="已打开的文档">
        <template v-for="doc in tabs" :key="doc.id">
          <TabsTrigger
            :value="doc.id"
            :title="doc.title"
            class="w-28 flex-none scroll-mr-8 justify-start sm:w-40"
            @keydown.delete.prevent="$emit('close', doc.id)"
            ><FileText /><span class="max-w-40 truncate">{{
              doc.title
            }}</span></TabsTrigger
          >
          <IconButton
            v-if="tabs.length > 1"
            :label="'关闭' + doc.title"
            size="icon-xs"
            @click="$emit('close', doc.id)"
            ><X
          /></IconButton> </template
      ></TabsList>
      <span v-else class="block truncate">{{ fallback }}</span>
    </ScrollArea>
    <slot />
    <IconButton
      v-if="tabs.length"
      class="max-lg:hidden"
      :disabled="!outlineAvailable"
      :label="outline ? '收起文档侧栏' : '展开文档侧栏'"
      :aria-expanded="outlineAvailable && outline"
      @click="outline = !outline"
      ><PanelRight
    /></IconButton>
  </div>
</template>
