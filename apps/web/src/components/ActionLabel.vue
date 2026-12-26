<script setup lang="ts">
withDefaults(
  defineProps<{ label: string; busy: boolean; busyLabel?: string }>(),
  { busyLabel: "处理中…" },
);
</script>

<template>
  <!-- 两种文案共用一个网格单元，按较宽的一种排版。只向读屏器提供当前文案。 -->
  <span class="inline-grid place-items-center">
    <span class="invisible col-start-1 row-start-1" aria-hidden="true">{{
      busy ? label : busyLabel
    }}</span>
    <span class="col-start-1 row-start-1">{{ busy ? busyLabel : label }}</span>
  </span>
</template>
