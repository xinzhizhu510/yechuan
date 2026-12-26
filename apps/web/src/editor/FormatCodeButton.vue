<script setup lang="ts">
import { Braces } from "@lucide/vue";
import { Button } from "@/components/ui/button";
import { Spinner } from "@/components/ui/spinner";
import { Kbd } from "@/components/ui/kbd";
import {
  Tooltip,
  TooltipTrigger,
  TooltipContent,
} from "@/components/ui/tooltip";

defineProps<{ busy: boolean; disabled: boolean; block: boolean }>();
const emit = defineEmits<{ run: [] }>();
const shortcut = /Mac|iPhone|iPad/.test(navigator.platform)
  ? "⇧ ⌥ F"
  : "Shift Alt F";
</script>

<template>
  <Tooltip>
    <TooltipTrigger as-child>
      <Button
        type="button"
        variant="ghost"
        size="sm"
        :disabled="busy || disabled"
        class="w-29"
        aria-keyshortcuts="Alt+Shift+F"
        :aria-busy="busy"
        @mousedown.prevent
        @click="emit('run')"
      >
        <Spinner v-if="busy" aria-label="正在格式化" />
        <Braces v-else />
        {{ busy ? "格式化中" : "格式化代码" }}
      </Button>
    </TooltipTrigger>
    <TooltipContent>
      {{ block ? "格式化整个代码块" : "格式化选中的 JSON" }}
      <Kbd>{{ shortcut }}</Kbd>
    </TooltipContent>
  </Tooltip>
</template>
