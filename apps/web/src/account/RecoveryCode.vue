<script setup lang="ts">
import { Copy, KeyRound } from "@lucide/vue";
import { Button } from "@/components/ui/button";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { toast } from "@/lib/feedback";
const props = defineProps<{ code: string }>();
async function copy() {
  try {
    await navigator.clipboard.writeText(props.code);
    toast.success("已复制恢复码");
  } catch {
    toast.error("请选中恢复码手动复制");
  }
}
</script>
<template>
  <Alert>
    <KeyRound /><AlertTitle>请保存一次性恢复码</AlertTitle>
    <AlertDescription>
      <p>
        仅显示这一次。请保存在密码管理器中，切勿发给其他人。使用或更换密码后即失效。
      </p>
      <code class="my-2 select-all wrap-anywhere text-foreground">{{
        code
      }}</code>
      <Button type="button" size="sm" variant="outline" @click="copy"
        ><Copy />复制恢复码</Button
      >
    </AlertDescription>
  </Alert>
</template>
