<script setup lang="ts">
import { onScopeDispose, ref } from "vue";
import {
  AlertDialog,
  AlertDialogTitle,
  AlertDialogHeader,
  AlertDialogFooter,
  AlertDialogCancel,
  AlertDialogDescription,
} from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";
import DialogLayout from "@/components/DialogLayout.vue";
import DialogBody from "@/components/DialogBody.vue";
const open = ref(false);
const preview = ref(false);
let resolve: ((ok: boolean) => void) | undefined;
function confirm(hasPreview: boolean) {
  if (resolve) return Promise.resolve(false);
  preview.value = hasPreview;
  open.value = true;
  return new Promise<boolean>((done) => {
    resolve = done;
  });
}
function finish(ok = false) {
  open.value = false;
  resolve?.(ok);
  resolve = undefined;
}
onScopeDispose(() => finish());
defineExpose({ confirm, finish });
</script>
<template>
  <AlertDialog :open="open" @update:open="!$event && finish()">
    <DialogLayout confirmation>
      <AlertDialogHeader
        ><AlertDialogTitle>切换空间？</AlertDialogTitle></AlertDialogHeader
      >
      <DialogBody
        ><AlertDialogDescription>{{
          preview
            ? "当前预览会关闭，返回此空间后需重新预览。"
            : "本次修改会先保存到原空间，保存成功后才会切换。若有冲突，请留在此处处理。"
        }}</AlertDialogDescription></DialogBody
      >
      <AlertDialogFooter
        ><AlertDialogCancel>留在此处</AlertDialogCancel
        ><Button @click="finish(true)">{{
          preview ? "关闭预览并切换" : "保存并切换"
        }}</Button></AlertDialogFooter
      >
    </DialogLayout>
  </AlertDialog>
</template>
