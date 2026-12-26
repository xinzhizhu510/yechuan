<script setup lang="ts">
import type { PrimitiveProps } from "reka-ui";
import type { HTMLAttributes } from "vue";

import type { VariantProps } from "class-variance-authority";
import { cn } from "cn";
import { Primitive } from "reka-ui";
import { buttonVariants } from ".";

const props = withDefaults(
  defineProps<
    PrimitiveProps & {
      class?: HTMLAttributes["class"];
      variant?: VariantProps<typeof buttonVariants>["variant"];
      size?: VariantProps<typeof buttonVariants>["size"];
    }
  >(),
  { as: "button" },
);
</script>

<template>
  <Primitive
    data-slot="button"
    :data-variant="variant"
    :data-size="size"
    :as="as"
    :as-child="asChild"
    :class="cn(buttonVariants({ variant, size }), props.class)"
  >
    <slot />
  </Primitive>
</template>
