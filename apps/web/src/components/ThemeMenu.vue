<script setup lang="ts">
import { Monitor, Moon, Sun } from "@lucide/vue";
import { themeLabels, useTheme } from "@/composables/useTheme";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";

const { mode, dark } = useTheme();
const icons = { light: Sun, dark: Moon, auto: Monitor };
function selectMode(value: unknown) {
  if (value === "light" || value === "dark" || value === "auto")
    mode.value = value;
}
</script>

<template>
  <DropdownMenu>
    <Tooltip>
      <TooltipTrigger as-child>
        <DropdownMenuTrigger as-child>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label="切换外观"
          >
            <Moon v-if="dark" /><Sun v-else />
          </Button>
        </DropdownMenuTrigger>
      </TooltipTrigger>
      <TooltipContent>切换外观</TooltipContent>
    </Tooltip>
    <DropdownMenuContent align="end" aria-label="外观">
      <DropdownMenuRadioGroup
        :model-value="mode"
        @update:model-value="selectMode"
      >
        <DropdownMenuRadioItem
          v-for="(icon, value) in icons"
          :key="value"
          :value="value"
        >
          <component :is="icon" />{{ themeLabels[value] }}
        </DropdownMenuRadioItem>
      </DropdownMenuRadioGroup>
    </DropdownMenuContent>
  </DropdownMenu>
</template>
