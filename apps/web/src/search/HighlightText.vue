<script setup lang="ts">
import { computed } from "vue";
import { segments } from "./model";
const props = defineProps<{ text: string; terms: string[] }>();
const parts = computed(() => segments(props.text, props.terms));
</script>
<template>
  <template v-for="(part, i) in parts" :key="i"
    ><mark v-if="i % 2" class="bg-primary/15 text-inherit">{{ part }}</mark
    ><template v-else>{{ part }}</template></template
  >
</template>
