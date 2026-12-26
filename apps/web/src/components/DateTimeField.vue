<script setup lang="ts">
import { ref, watch } from "vue";
import { CalendarDays } from "@lucide/vue";
import { Button } from "@/components/ui/button";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import { SelectItem } from "@/components/ui/select";
import DateCalendar from "./DateCalendar.vue";
import DialogBody from "./DialogBody.vue";
import OptionSelect from "./OptionSelect.vue";

defineOptions({ inheritAttrs: false });
const props = defineProps<{
  label: string;
  disabled?: boolean;
  withTime?: boolean;
}>();
const model = defineModel<string>({ required: true });
const open = ref(false);
const selected = ref("");
const clock = ref(["00", "00"]);
const pad = (n: number) => String(n).padStart(2, "0");

watch(
  () => props.disabled,
  (disabled) => {
    if (disabled) open.value = false;
  },
);
watch(open, (visible) => {
  if (!visible) return;
  // 只在打开时初始化本地时间。取消或点到浮层外时不提交半选的日期和时分。
  const now = new Date();
  selected.value = model.value.slice(0, 10);
  clock.value = model.value.includes("T")
    ? model.value.slice(11).split(":")
    : [pad(now.getHours()), pad(now.getMinutes())];
});
function commit(date: string) {
  if (props.disabled) return;
  model.value =
    date && props.withTime ? date + "T" + clock.value.join(":") : date;
  open.value = false;
}
function choose(date: string) {
  if (props.withTime) selected.value = date;
  else commit(date);
}
</script>
<template>
  <Popover v-model:open="open">
    <PopoverTrigger as-child>
      <Button
        v-bind="$attrs"
        type="button"
        variant="outline"
        class="w-full min-w-0 justify-start"
        :disabled="disabled"
        :aria-label="model ? label + ' ' + model.replace('T', ' ') : label"
      >
        <CalendarDays />
        <span class="truncate">{{ model.replace("T", " ") || label }}</span>
      </Button>
    </PopoverTrigger>
    <PopoverContent align="start" class="w-72 p-0" :aria-label="label">
      <DialogBody class="max-h-(--reka-popover-content-available-height)">
        <div class="grid gap-2 p-3">
          <DateCalendar
            :from="selected"
            @choose="choose"
            v-slot="{ visible, chooseToday }"
          >
            <div v-if="withTime" class="flex items-center gap-2">
              <span class="text-sm">时间</span>
              <OptionSelect
                v-for="(name, i) in ['时', '分']"
                :key="name"
                v-model="clock[i]"
                :aria-label="name"
                size="sm"
                class="flex-1"
              >
                <SelectItem
                  v-for="n in i ? 60 : 24"
                  :key="n"
                  :value="pad(n - 1)"
                  >{{ pad(n - 1) }} {{ name }}</SelectItem
                >
              </OptionSelect>
            </div>
            <div class="flex items-center gap-2">
              <Button
                type="button"
                size="sm"
                variant="ghost"
                :disabled="!model"
                @click="commit('')"
                >清空</Button
              >
              <Button
                type="button"
                size="sm"
                variant="outline"
                @click="chooseToday"
                >今天</Button
              >
              <Button
                v-if="withTime"
                type="button"
                size="sm"
                class="ml-auto"
                :disabled="!visible(selected)"
                @click="commit(selected)"
                >确定</Button
              >
            </div>
          </DateCalendar>
        </div>
      </DialogBody>
    </PopoverContent>
  </Popover>
</template>
