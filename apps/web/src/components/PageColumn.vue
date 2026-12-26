<script setup lang="ts">
import { computed } from "vue";

const widths = {
  form: "[--page-width:48rem]",
  cards: "[--page-width:72rem]",
  wide: "[--page-width:90rem]",
  full: "[--page-width:100%]",
};
const props = withDefaults(defineProps<{ size?: keyof typeof widths }>(), {
  size: "form",
});
const width = computed(() => widths[props.size]);
</script>

<template>
  <!-- 标题按完整主栏计算居中。左侧留白不足时，仅为菜单按钮和折叠标志让位。 -->
  <div
    v-if="$slots.navigation"
    :class="width"
    class="grid min-w-0 grid-cols-[minmax(max-content,1fr)_minmax(0,var(--page-width))_minmax(0,1fr)]"
  >
    <div class="flex h-14 items-center gap-2 pr-3">
      <slot name="navigation" />
    </div>
    <div class="min-w-0">
      <slot />
    </div>
  </div>
  <div
    v-else
    :class="width"
    class="mx-auto w-full min-w-0 max-w-(--page-width)"
  >
    <slot />
  </div>
</template>
