<script setup lang="ts">
import { ref, onScopeDispose } from "vue";
import {
  AlertDialog,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogCancel,
} from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";
import DialogLayout from "@/components/DialogLayout.vue";
import DialogBody from "@/components/DialogBody.vue";
const open = ref(false);
const info = ref({
  title: "",
  description: "",
  yes: "",
  other: "",
  danger: false,
});
let done: ((v: "yes" | "other" | "cancel") => void) | undefined;
function ask(
  title: string,
  description: string,
  yes: string,
  danger = false,
  other = "",
) {
  if (done) return Promise.resolve("cancel" as const);
  info.value = { title, description, yes, danger, other };
  open.value = true;
  return new Promise<"yes" | "other" | "cancel">((resolve) => {
    done = resolve;
  });
}
function close(result: "yes" | "other" | "cancel") {
  open.value = false;
  done?.(result);
  done = undefined;
}
onScopeDispose(() => close("cancel"));
defineExpose({ ask });
</script>
<template>
  <AlertDialog :open="open" @update:open="!$event && close('cancel')">
    <DialogLayout confirmation
      ><AlertDialogHeader
        ><AlertDialogTitle class="wrap-anywhere">{{
          info.title
        }}</AlertDialogTitle></AlertDialogHeader
      >
      <DialogBody
        ><AlertDialogDescription class="whitespace-pre-wrap wrap-anywhere">{{
          info.description
        }}</AlertDialogDescription></DialogBody
      >
      <AlertDialogFooter
        ><AlertDialogCancel>{{
          info.other ? "继续编辑" : "取消"
        }}</AlertDialogCancel>
        <Button v-if="info.other" variant="outline" @click="close('other')">{{
          info.other
        }}</Button>
        <Button
          :variant="info.danger ? 'destructive' : 'default'"
          @click="close('yes')"
          >{{ info.yes }}</Button
        ></AlertDialogFooter
      >
    </DialogLayout></AlertDialog
  >
</template>
