<script setup lang="ts">
defineProps<{ compact?: boolean }>();
</script>
<template>
  <span class="shrink-0 items-center gap-2" :class="{ 'inline-flex': !compact }"
    ><img
      src="/yechuan.svg"
      :width="compact ? 28 : 36"
      :alt="compact ? '页川' : ''"
    /><span v-if="!compact" class="text-2xl font-bold">页川</span></span
  >
</template>
