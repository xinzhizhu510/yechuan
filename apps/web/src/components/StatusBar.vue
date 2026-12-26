<script setup lang="ts">
import { Minus, Plus } from "@lucide/vue";
import { Button } from "@/components/ui/button";
import { ButtonGroup } from "@/components/ui/button-group";
import { Separator } from "@/components/ui/separator";
import IconButton from "./IconButton.vue";
defineProps<{ words: number }>();
const zoom = defineModel<number>({ required: true });
</script>
<template>
  <Separator />
  <footer class="@container shrink-0">
    <div
      class="grid h-11 grid-cols-[minmax(0,1fr)_auto] items-center px-3 text-sm whitespace-nowrap text-muted-foreground @[36rem]:px-5 @[52rem]:grid-cols-[1fr_auto_1fr]"
    >
      <span
        class="min-w-0 truncate"
        :title="words.toLocaleString('zh-CN') + ' 字'"
      >
        {{ words.toLocaleString("zh-CN") }} 字<span
          class="ml-3 hidden @[36rem]:inline"
          >预计阅读 {{ Math.ceil(words / 400) }} 分钟</span
        ></span
      >
      <span class="hidden @[52rem]:block">汇万千文字，成知识之川。</span>
      <div class="flex items-center justify-end gap-1">
        <slot />
        <ButtonGroup class="justify-self-end" aria-label="文档缩放">
          <IconButton label="缩小" :disabled="zoom <= 80" @click="zoom -= 10"
            ><Minus
          /></IconButton>
          <Button
            variant="ghost"
            size="sm"
            class="w-16 tabular-nums"
            title="重置缩放"
            @click="zoom = 100"
            >{{ zoom }}%</Button
          >
          <IconButton label="放大" :disabled="zoom >= 150" @click="zoom += 10"
            ><Plus
          /></IconButton> </ButtonGroup
        ><slot name="end" />
      </div>
    </div>
  </footer>
</template>
