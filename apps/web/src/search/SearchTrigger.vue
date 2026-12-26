<script setup lang="ts">
import { useSpaces } from "@/spaces/context";
import { inject } from "vue";
import { Search } from "@lucide/vue";
import { Button } from "@/components/ui/button";
import { Kbd } from "@/components/ui/kbd";
import { useSidebar } from "@/components/ui/sidebar";
import { openSearch } from "./navigation";
const { current: space } = useSpaces();
const activate = inject(openSearch)!;
const { setOpenMobile } = useSidebar();
const mac = /Mac|iPhone|iPad/.test(navigator.platform);
function show() {
  setOpenMobile(false);
  activate();
}
</script>
<template>
  <Button
    variant="outline"
    class="w-full justify-start"
    aria-label="全局搜索"
    @click="show"
    ><Search /><span class="truncate">在{{ space.name }}中搜索</span
    ><Kbd class="ml-auto">{{ mac ? "⌘ K" : "Ctrl K" }}</Kbd></Button
  >
</template>
