<script setup lang="ts">
import { ref } from "vue";
import { Search, X } from "@lucide/vue";
import { Button } from "@/components/ui/button";
import {
  InputGroup,
  InputGroupInput,
  InputGroupAddon,
  InputGroupButton,
} from "@/components/ui/input-group";
import {
  Tooltip,
  TooltipTrigger,
  TooltipContent,
} from "@/components/ui/tooltip";
defineProps<{ disabled?: boolean; placeholder: string }>();
defineEmits<{ search: []; reset: [] }>();
const keyword = defineModel<string>({ required: true });
const input = ref<InstanceType<typeof InputGroupInput>>();
const composing = ref(false);
function clearKeyword() {
  keyword.value = "";
  input.value?.$el.focus();
}
</script>
<template>
  <div class="@container w-full min-w-0 shrink-0">
    <form
      novalidate
      class="grid w-full min-w-0 grid-cols-1 items-center gap-2 @min-[400px]:grid-cols-2 @min-[600px]:grid-cols-3 @min-[800px]:grid-cols-4 @min-[1360px]:grid-cols-6"
      @submit.prevent="!disabled && !composing && $emit('search')"
    >
      <InputGroup>
        <InputGroupInput
          ref="input"
          v-model="keyword"
          :disabled="disabled"
          @compositionstart="composing = true"
          @compositionend="composing = false"
          @blur="composing = false"
          :placeholder="placeholder"
          :aria-label="placeholder"
          maxlength="64"
        />
        <InputGroupAddon v-if="keyword && !disabled" align="inline-end"
          ><Tooltip
            ><TooltipTrigger as-child
              ><InputGroupButton
                size="icon-xs"
                aria-label="清空搜索词"
                type="button"
                @click="clearKeyword"
                ><X /></InputGroupButton></TooltipTrigger
            ><TooltipContent>清空搜索词</TooltipContent></Tooltip
          ></InputGroupAddon
        >
      </InputGroup>
      <slot />
      <div class="flex min-w-0 flex-wrap items-center gap-2">
        <Button type="submit" :disabled="disabled"
          ><Search data-icon="inline-start" />搜索</Button
        >
        <Button
          type="button"
          variant="outline"
          :disabled="disabled"
          @click="$emit('reset')"
          >重置</Button
        >
      </div>
    </form>
  </div>
</template>
