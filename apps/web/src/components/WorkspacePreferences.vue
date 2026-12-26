<script setup lang="ts">
import { SlidersHorizontal } from "@lucide/vue";
import { useId } from "vue";
import { themeLabels, useTheme } from "@/composables/useTheme";
import {
  useWorkspacePreferences,
  widths,
} from "@/composables/useWorkspacePreferences";
import DialogBody from "@/components/DialogBody.vue";
import { Button } from "@/components/ui/button";
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";

defineProps<{ hideSidebar?: boolean }>();
const id = useId();
const { mode } = useTheme();
const { left, right } = useWorkspacePreferences();
// 保留偏好本身的引用，切换账号或访客身份后始终读写当前身份的设置。
const settings = [
  { key: "theme", label: "外观", model: mode, options: themeLabels },
  { key: "left", label: "侧栏宽度", model: left, options: widths },
  { key: "right", label: "右栏宽度", model: right, options: widths },
] as const;
</script>

<template>
  <Popover>
    <Tooltip>
      <TooltipTrigger as-child>
        <PopoverTrigger as-child>
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label="显示设置"
          >
            <SlidersHorizontal />
          </Button>
        </PopoverTrigger>
      </TooltipTrigger>
      <TooltipContent>显示设置</TooltipContent>
    </Tooltip>
    <PopoverContent
      align="end"
      side="top"
      class="flex max-h-[var(--reka-popover-content-available-height)] flex-col overflow-hidden p-0"
      :aria-labelledby="id"
    >
      <h2 :id="id" class="shrink-0 px-4 pt-4 text-sm font-medium">显示设置</h2>
      <DialogBody>
        <FieldGroup class="gap-3 p-4">
          <template v-for="setting in settings" :key="setting.key">
            <Field
              v-if="setting.key !== 'left' || !hideSidebar"
              orientation="horizontal"
              :class="{
                'max-md:hidden': setting.key === 'left',
                'max-lg:hidden': setting.key === 'right',
              }"
            >
              <FieldLabel :for="id + '-' + setting.key" class="shrink-0">
                {{ setting.label }}
              </FieldLabel>
              <Select v-model="setting.model.value">
                <SelectTrigger
                  :id="id + '-' + setting.key"
                  size="sm"
                  class="w-36 min-w-0"
                >
                  <SelectValue />
                </SelectTrigger>
                <SelectContent align="end">
                  <SelectGroup>
                    <SelectItem
                      v-for="[value, label] in Object.entries(setting.options)"
                      :key="value"
                      :value="value"
                    >
                      {{ label }}
                    </SelectItem>
                  </SelectGroup>
                </SelectContent>
              </Select>
            </Field>
          </template>
        </FieldGroup>
      </DialogBody>
    </PopoverContent>
  </Popover>
</template>
