<script setup lang="ts">
import type { PrimitiveProps } from "reka-ui";
import type { HTMLAttributes } from "vue";

import { reactiveOmit } from "@vueuse/core";
import type { VariantProps } from "class-variance-authority";
import { cn } from "cn";
import { Primitive } from "reka-ui";
import { badgeVariants } from ".";

const props = withDefaults(
  defineProps<
    PrimitiveProps & {
      class?: HTMLAttributes["class"];
      variant?: VariantProps<typeof badgeVariants>["variant"];
    }
  >(),
  { as: "span" },
);

const delegatedProps = reactiveOmit(props, "class", "variant");
</script>

<template>
  <Primitive
    data-slot="badge"
    :class="cn(badgeVariants({ variant }), props.class)"
    v-bind="delegatedProps"
  >
    <slot />
  </Primitive>
</template>
