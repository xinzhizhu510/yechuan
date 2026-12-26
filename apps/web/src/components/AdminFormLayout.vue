<script setup lang="ts">
import { ScrollArea } from "@/components/ui/scroll-area";
import PageColumn from "./PageColumn.vue";

defineProps<{ formId?: string; label: string }>();
defineEmits<{ submit: [] }>();
</script>

<template>
  <!-- 滚动视口占满主栏，内外各留 4 px 给焦点环。 -->
  <ScrollArea
    :viewport-label="label"
    class="-m-1 min-h-0 min-w-0 flex-1 overflow-hidden [&>[data-slot=scroll-area-viewport]]:overscroll-contain"
  >
    <div class="p-1">
      <PageColumn class="@container/form grid grid-cols-1 gap-6">
        <slot name="overview" />
        <form
          v-if="formId"
          :id="formId"
          class="grid min-w-0 grid-cols-1 gap-6"
          novalidate
          @submit.prevent="$emit('submit')"
        >
          <slot />
          <div v-if="$slots.actions" class="flex flex-wrap items-center gap-2">
            <slot name="actions" />
          </div>
        </form>
        <!-- 只读详情或多个独立表单各自管理提交，避免生成嵌套 form。 -->
        <slot v-else />
        <slot name="after" />
      </PageColumn>
    </div>
  </ScrollArea>
</template>
