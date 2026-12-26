<script setup lang="ts">
import { computed, nextTick, ref, useId, watch } from "vue";
import { useMediaQuery } from "@vueuse/core";
import { ChevronLeft, ChevronRight } from "@lucide/vue";
import { Button } from "@/components/ui/button";
import { Field, FieldError } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { SelectItem } from "@/components/ui/select";
import IconButton from "./IconButton.vue";
import OptionSelect from "./OptionSelect.vue";

const props = defineProps<{
  from?: string | null;
  to?: string | null;
  min?: string | null;
  max?: string | null;
  range?: boolean;
  active?: "from" | "to";
}>();
const emit = defineEmits<{ choose: [date: string] }>();
const wide = useMediaQuery("(min-width: 640px)");
const yearError = useId();
const grid = ref<HTMLElement>();
const pad = (n: number) => String(n).padStart(2, "0");
const now = new Date();
const today = [
  now.getFullYear(),
  pad(now.getMonth() + 1),
  pad(now.getDate()),
].join("-");
const year = ref("");
const month = ref("");
const validYear = computed(
  () => /^\d{4}$/.test(year.value) && Number(year.value) > 0,
);
const prefix = computed(() => year.value + "-" + month.value);
const outside = (date: string) =>
  !!((props.min && date < props.min) || (props.max && date > props.max));
const selected = (day: string) => props.from === day || props.to === day;
const between = (day: string) =>
  props.from && props.to && day > props.from && day < props.to;

function showMonth(date: string) {
  year.value = date.slice(0, 4);
  month.value = date.slice(5, 7);
}

// 以 UTC 运算自然日，避免夏令时变更造成跳日。筛选和选中始终使用 YYYY-MM-DD。
function shift(date: string, months: number, days = 0) {
  const value = new Date(date + "T00:00:00Z");
  value.setUTCMonth(value.getUTCMonth() + months, value.getUTCDate() + days);
  if (value.getUTCFullYear() < 1 || value.getUTCFullYear() > 9999) return "";
  return value.toISOString().slice(0, 10);
}

function adjacent(step: number) {
  if (!validYear.value) return "";
  return shift(prefix.value + "-01", step).slice(0, 7);
}
function panel(key: string) {
  const date = new Date(key + "-01T00:00:00Z");
  const offset = (date.getUTCDay() + 6) % 7;
  date.setUTCMonth(date.getUTCMonth() + 1, 0);
  const days = Array.from(
    { length: date.getUTCDate() },
    (_, i) => key + "-" + pad(i + 1),
  );
  return { key, offset, days };
}
const panels = computed(() => {
  if (!validYear.value) return [];
  const next = adjacent(1);
  return props.range && wide.value && next
    ? [panel(prefix.value), panel(next)]
    : [panel(prefix.value)];
});
const visible = (date: string) =>
  panels.value.some((item) => date.startsWith(item.key));
const focused = ref("");
const activeDate = computed(() =>
  props.active === "to" ? props.to : props.from,
);
const tabStop = computed(() =>
  [
    focused.value,
    activeDate.value,
    props.from,
    props.to,
    today,
    ...panels.value.flatMap((item) => item.days),
  ].find((day) => day && visible(day) && !outside(day)),
);

watch(
  [activeDate, wide],
  ([date]) => {
    const target = date || props.from || props.to || today;
    if (!visible(target)) showMonth(target);
    focused.value = target;
  },
  { immediate: true },
);

const steps: Record<string, number> = {
  ArrowLeft: -1,
  ArrowRight: 1,
  ArrowUp: -7,
  ArrowDown: 7,
};
async function navigate(event: KeyboardEvent, day: string) {
  const step = steps[event.key];
  if (!step) return;
  event.preventDefault();
  const target = shift(day, 0, step);
  if (!target || outside(target)) return;
  if (!visible(target)) showMonth(adjacent(Math.sign(step)));
  focused.value = target;
  await nextTick();
  grid.value
    ?.querySelector<HTMLElement>('[data-day="' + target + '"]')
    ?.focus();
}
function choose(day: string) {
  if (outside(day)) return;
  if (!visible(day)) showMonth(day);
  emit("choose", day);
}
</script>
<template>
  <Field class="min-w-0" :data-invalid="!validYear">
    <div class="mx-auto flex max-w-64 items-center gap-2">
      <IconButton
        label="上个月"
        :disabled="!adjacent(-1)"
        @click="showMonth(adjacent(-1))"
        ><ChevronLeft
      /></IconButton>
      <Input
        v-model="year"
        class="flex-1"
        inputmode="numeric"
        maxlength="4"
        aria-label="年份"
        :aria-invalid="!validYear"
        :aria-describedby="!validYear ? yearError : undefined"
      />
      <OptionSelect v-model="month" class="w-22 shrink-0" aria-label="月份">
        <SelectItem v-for="i in 12" :key="i" :value="pad(i)"
          >{{ i }} 月</SelectItem
        >
      </OptionSelect>
      <IconButton
        label="下个月"
        :disabled="!adjacent(1)"
        @click="showMonth(adjacent(1))"
        ><ChevronRight
      /></IconButton>
    </div>
  </Field>
  <!-- 为六周预留同一高度。弹层向上展开时，短月份或编辑年份都不应移动翻月按钮。 -->
  <div
    ref="grid"
    class="grid content-start items-start gap-4"
    :class="[
      range && wide ? 'min-h-64' : 'min-h-58',
      panels.length === 2 && 'grid-cols-2',
    ]"
  >
    <FieldError v-if="!validYear" :id="yearError"
      >请输入 0001 至 9999 的四位年份。</FieldError
    >
    <div
      v-for="item in panels"
      :key="item.key"
      class="grid grid-cols-7 justify-items-center gap-y-1"
    >
      <span v-if="panels.length === 2" class="col-span-7 text-sm font-medium"
        >{{ item.key.slice(0, 4) }} 年 {{ Number(item.key.slice(5)) }} 月</span
      >
      <span
        v-for="name in '一二三四五六日'"
        :key="name"
        class="text-xs text-muted-foreground"
        >{{ name }}</span
      >
      <span v-for="i in item.offset" :key="i" />
      <Button
        v-for="day in item.days"
        :key="day"
        type="button"
        size="icon-sm"
        :variant="
          selected(day)
            ? 'default'
            : between(day) || today === day
              ? 'secondary'
              : 'ghost'
        "
        :tabindex="tabStop === day ? 0 : -1"
        :data-day="day"
        :aria-label="day"
        :aria-pressed="selected(day)"
        :aria-current="today === day ? 'date' : undefined"
        :disabled="outside(day)"
        @click="choose(day)"
        @keydown="navigate($event, day)"
        >{{ Number(day.slice(-2)) }}</Button
      >
    </div>
  </div>
  <slot
    :chooseToday="() => choose(today)"
    :todayDisabled="outside(today)"
    :validYear="validYear"
    :visible="visible"
  />
</template>
