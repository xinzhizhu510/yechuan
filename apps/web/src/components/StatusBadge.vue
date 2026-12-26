<script setup lang="ts">
import { Badge } from "@/components/ui/badge";
const tones = {
  success: "bg-status-success text-status-success-foreground",
  neutral: "bg-status-neutral text-status-neutral-foreground",
  warning: "bg-status-warning text-status-warning-foreground",
  info: "bg-status-info text-status-info-foreground",
  danger: "bg-status-danger text-status-danger-foreground",
};
withDefaults(defineProps<{ tone?: keyof typeof tones }>(), { tone: "neutral" });
</script>
<template>
  <Badge variant="secondary" :class="tones[tone]"><slot /></Badge>
</template>
