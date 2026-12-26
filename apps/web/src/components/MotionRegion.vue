<script setup lang="ts">
import { vMotion } from "@/lib/motion";

// 菜单切换与同一菜单下的布局切换分别触发。复用容器，保留焦点和滚动视口。
withDefaults(
  defineProps<{
    preset?: "page" | "workspace";
    navigationKey?: string;
    layout?: string;
  }>(),
  { preset: "page" },
);
</script>

<template>
  <div v-motion:[preset]="navigationKey" v-motion:layout.change="layout">
    <slot />
  </div>
</template>
