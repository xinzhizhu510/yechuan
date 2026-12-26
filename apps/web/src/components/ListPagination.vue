<script setup lang="ts">
import { computed, ref, useId, watch } from "vue";
import {
  ChevronsLeft,
  ChevronLeft,
  ChevronRight,
  ChevronsRight,
  RefreshCw,
} from "@lucide/vue";
import { Button } from "@/components/ui/button";
import { ButtonGroup } from "@/components/ui/button-group";
import { Field, FieldError } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { ScrollArea } from "@/components/ui/scroll-area";
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import IconButton from "./IconButton.vue";
const props = defineProps<{
  // null 表示还没有可用的统计。保留分页控件，不能把加载或读取失败显示为零条。
  total: number | null;
  page: number;
  pageCount: number;
  pageSize: number;
  disabled: boolean;
  refreshError?: boolean;
  loading?: boolean;
  sizes?: number[];
}>();
const emit = defineEmits<{
  page: [value: number];
  size: [value: number];
  retry: [];
}>();
const blocked = computed(() => props.disabled || props.total === null);
const jumpError = useId();
const jump = ref(String(props.page));
const valid = computed(
  () =>
    blocked.value ||
    props.pageCount <= 1 ||
    (/^\d+$/.test(jump.value) &&
      Number(jump.value) >= 1 &&
      Number(jump.value) <= props.pageCount),
);
watch(
  () => [props.page, props.pageSize, props.total],
  () => {
    jump.value = String(props.page);
  },
);
function confirm() {
  if (!blocked.value && props.pageCount > 1 && valid.value)
    emit("page", Number(jump.value));
}
</script>
<template>
  <ScrollArea
    orientation="horizontal"
    class="@container/pager -mx-1 mt-auto min-w-0 shrink-0"
    :viewport-tabindex="-1"
  >
    <footer class="p-1">
      <form novalidate @submit.prevent="confirm">
        <!-- 只按可用宽度拆成两行，页码位数、校验和重试都不改变翻页按钮的位置。 -->
        <Field
          orientation="horizontal"
          class="flex-wrap justify-end-safe gap-x-2 gap-y-1 tabular-nums [@media(max-height:640px)]:flex-nowrap"
        >
          <div
            class="flex h-8 min-w-72 flex-1 items-center gap-1 @min-[40rem]/pager:min-w-86 @min-[40rem]/pager:gap-2"
          >
            <span v-if="total === null" class="text-sm text-muted-foreground"
              >—</span
            >
            <span
              v-else
              class="min-w-0 truncate text-sm text-muted-foreground"
              :title="'共 ' + total + ' 条'"
              >共 {{ total }} 条</span
            >
            <IconButton
              v-if="refreshError"
              label="重新加载"
              :disabled="loading"
              @click="emit('retry')"
              ><RefreshCw
            /></IconButton>
            <Select
              :model-value="String(pageSize)"
              :disabled="blocked"
              @update:model-value="emit('size', Number($event))"
            >
              <SelectTrigger
                size="sm"
                aria-label="每页条数"
                class="ml-auto w-29 shrink-0"
                ><SelectValue
              /></SelectTrigger>
              <SelectContent
                ><SelectGroup
                  ><SelectItem
                    v-for="size in props.sizes ?? [10, 20, 50, 100]"
                    :key="size"
                    :value="String(size)"
                    >{{ size }} 条/页</SelectItem
                  ></SelectGroup
                ></SelectContent
              >
            </Select>
            <div
              class="w-25 shrink-0 text-center text-sm @min-[40rem]/pager:w-34"
            >
              <FieldError
                v-if="!valid"
                :id="jumpError"
                class="truncate"
                :title="'请输入 1 至 ' + pageCount + ' 的页码'"
                >页码 1 至 {{ pageCount }}</FieldError
              >
              <span v-else-if="total === null" class="text-muted-foreground"
                >— / —</span
              >
              <span
                v-else
                class="block truncate text-muted-foreground"
                :title="'第 ' + page + ' / ' + pageCount + ' 页'"
                >第 {{ page }} / {{ pageCount }} 页</span
              >
            </div>
          </div>
          <div class="flex shrink-0 items-center gap-2">
            <ButtonGroup aria-label="翻页">
              <IconButton
                label="第一页"
                :disabled="blocked || page <= 1"
                @click="emit('page', 1)"
                ><ChevronsLeft
              /></IconButton>
              <IconButton
                label="上一页"
                :disabled="blocked || page <= 1"
                @click="emit('page', page - 1)"
                ><ChevronLeft
              /></IconButton>
              <IconButton
                label="下一页"
                :disabled="blocked || page >= pageCount"
                @click="emit('page', page + 1)"
                ><ChevronRight
              /></IconButton>
              <IconButton
                label="最后一页"
                :disabled="blocked || page >= pageCount"
                @click="emit('page', pageCount)"
                ><ChevronsRight
              /></IconButton>
            </ButtonGroup>
            <Input
              class="w-16"
              v-model="jump"
              :disabled="blocked || pageCount <= 1"
              inputmode="numeric"
              :aria-invalid="!valid"
              :aria-describedby="!valid ? jumpError : undefined"
              :aria-label="
                total === null
                  ? '跳转页码'
                  : '跳转页码（1 至 ' + pageCount + '）'
              "
            />
            <Button
              variant="outline"
              size="sm"
              type="submit"
              :disabled="blocked || pageCount <= 1 || !valid"
              >跳转</Button
            >
          </div>
        </Field>
      </form>
    </footer>
  </ScrollArea>
</template>
