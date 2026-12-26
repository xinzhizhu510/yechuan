<script setup lang="ts">
import { computed, nextTick, reactive, ref, watch } from "vue";
import { ChevronDown, X } from "@lucide/vue";
import { Button } from "@/components/ui/button";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import DateCalendar from "./DateCalendar.vue";
import DialogBody from "./DialogBody.vue";
import IconButton from "./IconButton.vue";

const props = defineProps<{ disabled?: boolean }>();
const from = defineModel<string | null>("from", { required: true });
const to = defineModel<string | null>("to", { required: true });
const open = ref(false);
const trigger = ref<InstanceType<typeof Button>>();
const labels = { from: "开始日期", to: "结束日期" };
const active = ref<keyof typeof labels>("from");
const draft = reactive({ from: from.value, to: to.value });
const clearable = computed(() => !props.disabled && !!(from.value || to.value));
const label = computed(() => {
  if (from.value && to.value) return from.value + " 至 " + to.value;
  if (from.value) return "自 " + from.value + " 起";
  if (to.value) return "截至 " + to.value;
  return "开始日期 至 结束日期";
});

watch(
  () => props.disabled,
  (disabled) => {
    if (disabled) open.value = false;
  },
);
watch(open, (visible) => {
  if (!visible) return;
  draft.from = from.value;
  draft.to = to.value;
  active.value = draft.from && !draft.to ? "to" : "from";
});

function choose(date: string) {
  draft[active.value] = date;
  // 选择一个端点后自动进入缺失的另一端，已完整的区间允许单独调整。
  if (!draft.from) active.value = "from";
  else if (!draft.to) active.value = "to";
}
function apply(start: string | null, end: string | null) {
  if (props.disabled || (start && end && start > end)) return;
  from.value = start;
  to.value = end;
  open.value = false;
}
async function clear() {
  apply(null, null);
  await nextTick();
  trigger.value?.$el.focus({ preventScroll: true });
}
</script>
<template>
  <div class="relative min-w-0">
    <Popover v-model:open="open">
      <PopoverTrigger as-child>
        <Button
          ref="trigger"
          type="button"
          variant="outline"
          class="w-full min-w-0 justify-between px-3"
          :disabled="disabled"
          :aria-label="'日期范围 ' + label"
          :title="label"
        >
          <span class="truncate">{{ label }}</span>
          <span v-if="clearable" class="size-4 shrink-0" />
          <ChevronDown v-else />
        </Button>
      </PopoverTrigger>
      <PopoverContent
        align="start"
        aria-label="日期范围"
        class="w-72 p-0 sm:w-[35rem]"
      >
        <DialogBody class="max-h-(--reka-popover-content-available-height)">
          <div class="grid gap-3 p-3">
            <div class="grid grid-cols-2 gap-2">
              <div
                v-for="(name, key) in labels"
                :key="key"
                class="relative min-w-0"
              >
                <Button
                  type="button"
                  :variant="active === key ? 'secondary' : 'outline'"
                  size="sm"
                  class="w-full justify-start pr-7 pl-2"
                  :aria-pressed="active === key"
                  :aria-label="name + ' ' + (draft[key] ?? '')"
                  @click="active = key"
                >
                  <span class="truncate">{{ draft[key] ?? name }}</span>
                </Button>
                <IconButton
                  v-if="draft[key] && !disabled"
                  :label="'清空' + name"
                  size="icon-xs"
                  class="absolute top-1/2 right-1 -translate-y-1/2"
                  @click="
                    draft[key] = null;
                    active = key;
                  "
                  ><X
                /></IconButton>
              </div>
            </div>
            <DateCalendar
              range
              :active="active"
              :from="draft.from"
              :to="draft.to"
              :min="active === 'to' ? draft.from : null"
              :max="active === 'from' ? draft.to : null"
              @choose="choose"
              v-slot="{ chooseToday, todayDisabled, validYear }"
            >
              <div class="flex items-center gap-2">
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  :disabled="todayDisabled"
                  @click="chooseToday"
                  >今天</Button
                >
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  class="ml-auto"
                  @click="open = false"
                  >取消</Button
                >
                <Button
                  type="button"
                  size="sm"
                  :disabled="!validYear"
                  @click="apply(draft.from, draft.to)"
                  >确定</Button
                >
              </div>
            </DateCalendar>
          </div>
        </DialogBody>
      </PopoverContent>
    </Popover>
    <IconButton
      v-if="clearable"
      label="清空日期范围"
      size="icon-xs"
      class="absolute top-1/2 right-2 -translate-y-1/2"
      @click="clear"
      ><X
    /></IconButton>
  </div>
</template>
