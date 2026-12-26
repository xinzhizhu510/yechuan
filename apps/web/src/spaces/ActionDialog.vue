<script setup lang="ts">
import ActionLabel from "@/components/ActionLabel.vue";
import {
  Dialog,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import DialogBody from "@/components/DialogBody.vue";
import DialogLayout from "@/components/DialogLayout.vue";
import type { DialogSize } from "@/components/dialogSizes";
import FormError from "@/components/FormError.vue";
import { useId } from "vue";
defineProps<{
  title: string;
  size?: DialogSize;
  description: string;
  confirm?: string;
  danger?: boolean;
  busy: boolean;
  blocked?: boolean;
  conflict?: string;
}>();
defineEmits<{ submit: []; reload: [] }>();
const open = defineModel<boolean>("open", { required: true });
const id = useId();
</script>
<template>
  <Dialog :open="open" @update:open="!busy && (open = $event)">
    <DialogLayout :size="size" :show-close-button="!busy">
      <DialogHeader>
        <DialogTitle>{{ title }}</DialogTitle>
      </DialogHeader>
      <DialogBody class="flex-auto">
        <form
          class="grid grid-cols-1 gap-4 p-1"
          :id="id"
          novalidate
          @submit.prevent="
            !busy && !blocked && !conflict && confirm && $emit('submit')
          "
        >
          <DialogDescription class="wrap-anywhere">{{
            description
          }}</DialogDescription>
          <slot />
          <FormError kind="review" v-if="conflict" :message="conflict" />
        </form>
      </DialogBody>
      <DialogFooter>
        <Button variant="outline" :disabled="busy" @click="open = false">{{
          confirm ? "取消" : "关闭"
        }}</Button>
        <Button
          v-if="conflict"
          type="button"
          :disabled="busy"
          @click="
            open = false;
            $emit('reload');
          "
          >关闭并刷新</Button
        >
        <Button
          v-else-if="confirm"
          :variant="danger ? 'destructive' : 'default'"
          type="submit"
          :form="id"
          :disabled="busy || blocked"
          ><ActionLabel :busy="busy" :label="confirm"
        /></Button>
      </DialogFooter>
    </DialogLayout>
  </Dialog>
</template>
