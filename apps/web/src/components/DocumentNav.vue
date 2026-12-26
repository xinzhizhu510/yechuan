<script setup lang="ts">
import BrandMark from "@/components/BrandMark.vue";
import WorkspacePreferences from "@/components/WorkspacePreferences.vue";
import { computed, nextTick, ref, watch } from "vue";
import { useEventListener } from "@vueuse/core";
import {
  BookOpen,
  ChevronDown,
  ChevronRight,
  FileText,
  Folder,
  Search,
} from "@lucide/vue";
import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import { Empty, EmptyDescription } from "@/components/ui/empty";
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from "@/components/ui/input-group";
import { Kbd } from "@/components/ui/kbd";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupLabel,
  SidebarGroupContent,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSub,
  SidebarMenuSubItem,
  SidebarMenuSubButton,
  SidebarSeparator,
  SidebarTrigger,
  useSidebar,
} from "@/components/ui/sidebar";
import type { Article } from "@/workspace";

const props = defineProps<{ docs: Article[]; selected: Article }>();
const emit = defineEmits<{ open: [doc: Article, focusTab: boolean] }>();
const { isMobile, setOpen, setOpenMobile } = useSidebar();
const search = ref("");
const field = ref<InstanceType<typeof InputGroupInput>>();
const shortcut = /Mac|iPhone|iPad/.test(navigator.platform) ? "⌘K" : "Ctrl K";
const expanded = ref(new Set([props.selected.section]));
const query = computed(() => search.value.trim().toLowerCase());
const matches = computed(() =>
  props.docs.filter((doc) =>
    [doc.section, doc.title, doc.body]
      .join(" ")
      .toLowerCase()
      .includes(query.value),
  ),
);
const sections = computed(() => {
  const groups = new Map<string, Article[]>();
  for (const doc of matches.value) {
    const items = groups.get(doc.section) ?? [];
    items.push(doc);
    groups.set(doc.section, items);
  }
  return groups;
});

function setExpanded(section: string, open: boolean) {
  if (open) expanded.value.add(section);
  else expanded.value.delete(section);
}
function select(doc: Article) {
  setExpanded(doc.section, true);
  setOpenMobile(false);
  // 手机抽屉关闭时把焦点交给新标签，防止自动聚焦原标签并切回旧文章。
  emit("open", doc, isMobile.value);
}
function openFirst(event: KeyboardEvent) {
  if (!event.isComposing && matches.value[0]) select(matches.value[0]);
}

watch(
  () => props.selected,
  (doc) => setExpanded(doc.section, true),
);
watch(isMobile, () => setOpenMobile(false));
useEventListener("keydown", async (event) => {
  if (event.isComposing || event.defaultPrevented || event.keyCode === 229)
    return;
  if (event.key === "Escape" && event.target === field.value?.$el)
    search.value = "";
  if (document.querySelector('[role="dialog"],[role="alertdialog"]')) return;
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
    event.preventDefault();
    if (isMobile.value) setOpenMobile(true);
    else setOpen(true);
    await nextTick();
    field.value?.$el.focus({ preventScroll: true });
  }
});
</script>
<template>
  <Sidebar>
    <SidebarHeader class="gap-4 p-4">
      <div class="flex items-center gap-2">
        <BrandMark />
        <SidebarTrigger v-if="isMobile" class="ml-auto" aria-label="关闭侧栏" />
      </div>
      <InputGroup>
        <InputGroupInput
          ref="field"
          v-model="search"
          type="search"
          aria-label="搜索示例文档"
          placeholder="搜索示例文档"
          @keydown.enter="openFirst"
        />
        <InputGroupAddon><Search /></InputGroupAddon>
        <InputGroupAddon v-if="!search && !isMobile" align="inline-end">
          <Kbd>{{ shortcut }}</Kbd>
        </InputGroupAddon>
      </InputGroup>
    </SidebarHeader>
    <SidebarSeparator />
    <SidebarContent>
      <SidebarGroup role="navigation" aria-label="文集">
        <SidebarGroupLabel>{{ query ? "搜索结果" : "文集" }}</SidebarGroupLabel>
        <SidebarGroupContent>
          <Empty v-if="!matches.length">
            <EmptyDescription role="status">没有找到相关示例</EmptyDescription>
          </Empty>
          <SidebarMenu v-else>
            <SidebarMenuItem>
              <SidebarGroupLabel class="gap-2"
                ><BookOpen />前端开发</SidebarGroupLabel
              >
            </SidebarMenuItem>
            <Collapsible
              v-for="[section, items] in sections"
              :key="section"
              as-child
              :open="!!query || expanded.has(section)"
              :disabled="!!query"
              @update:open="setExpanded(section, $event)"
            >
              <SidebarMenuItem>
                <CollapsibleTrigger as-child>
                  <SidebarMenuButton>
                    <Folder /><span>{{ section }}</span>
                    <ChevronDown
                      v-if="query || expanded.has(section)"
                      class="ml-auto"
                    />
                    <ChevronRight v-else class="ml-auto" />
                  </SidebarMenuButton>
                </CollapsibleTrigger>
                <CollapsibleContent>
                  <SidebarMenuSub>
                    <SidebarMenuSubItem v-for="doc in items" :key="doc.id">
                      <SidebarMenuSubButton
                        as="button"
                        class="w-full"
                        :is-active="doc.id === selected.id"
                        :aria-current="
                          doc.id === selected.id ? 'page' : undefined
                        "
                        @click="select(doc)"
                      >
                        <FileText /><span>{{ doc.title }}</span>
                      </SidebarMenuSubButton>
                    </SidebarMenuSubItem>
                  </SidebarMenuSub>
                </CollapsibleContent>
              </SidebarMenuItem>
            </Collapsible>
          </SidebarMenu>
        </SidebarGroupContent>
      </SidebarGroup>
    </SidebarContent>
    <SidebarSeparator />
    <SidebarFooter class="flex-row items-center gap-2 p-3">
      <Avatar><AvatarFallback>阅</AvatarFallback></Avatar>
      访客
      <WorkspacePreferences />
      <Button as="a" href="#" class="ml-auto" variant="secondary" size="sm"
        >返回首页</Button
      >
    </SidebarFooter>
  </Sidebar>
</template>
