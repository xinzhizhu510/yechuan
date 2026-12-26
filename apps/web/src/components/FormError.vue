<script setup lang="ts">
import { CircleAlert } from "@lucide/vue";
import { Alert, AlertDescription } from "@/components/ui/alert";
// 仅保留需要用户处理的状态。一次性的操作结果由全局 Toast 通知。
const labels = {
  review: "请核对操作结果或最新状态",
  conflict: "当前内容已变更",
  validation: "请检查表单",
};
defineProps<{ kind: keyof typeof labels; message: string }>();
</script>
<template>
  <Alert
    v-if="message"
    :aria-label="labels[kind]"
    :variant="kind === 'validation' ? 'destructive' : 'default'"
    class="shrink-0"
    ><CircleAlert /><AlertDescription class="wrap-anywhere">{{
      message
    }}</AlertDescription></Alert
  >
</template>
