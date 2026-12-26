<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useElementSize } from "@vueuse/core";
import {
  ChevronLeft,
  ChevronRight,
  Maximize,
  Minus,
  Plus,
  RotateCcw,
  RotateCw,
} from "@lucide/vue";
import {
  Dialog,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@/components/ui/dialog";
import { ButtonGroup } from "@/components/ui/button-group";
import DialogLayout from "./DialogLayout.vue";
import IconButton from "./IconButton.vue";

const props = defineProps<{
  images: { src: string; alt: string }[];
  initial: number;
}>();
const open = defineModel<boolean>("open", { required: true });
const emit = defineEmits<{ closed: [] }>();
const index = ref(props.initial);
const current = computed(() => props.images[index.value]);
const viewport = ref<HTMLElement>();
const { width, height } = useElementSize(viewport);
const zoom = ref(1),
  rotation = ref(0),
  x = ref(0),
  y = ref(0);
const rotated = computed(() => rotation.value % 180 !== 0);
const w = computed(() => (rotated.value ? height.value : width.value));
const h = computed(() => (rotated.value ? width.value : height.value));
let drag: { pointer: number; x: number; y: number } | undefined;
function fit() {
  zoom.value = 1;
  x.value = y.value = 0;
  drag = undefined;
}
watch([width, height, rotation], fit);
function step(delta: number) {
  if (props.images.length < 2) return;
  index.value =
    (index.value + delta + props.images.length) % props.images.length;
  rotation.value = 0;
  fit();
}
function move(left: number, top: number) {
  const maxX = (width.value * (zoom.value - 1)) / 2;
  const maxY = (height.value * (zoom.value - 1)) / 2;
  x.value = Math.max(-maxX, Math.min(maxX, left));
  y.value = Math.max(-maxY, Math.min(maxY, top));
}
function scale(delta: number) {
  zoom.value = Math.max(1, Math.min(5, zoom.value + delta));
  move(x.value, y.value);
}
function pointerDown(event: PointerEvent) {
  if (zoom.value === 1 || event.button !== 0 || !event.isPrimary) return;
  viewport.value?.setPointerCapture(event.pointerId);
  drag = {
    pointer: event.pointerId,
    x: event.clientX - x.value,
    y: event.clientY - y.value,
  };
}
function pointerMove(event: PointerEvent) {
  if (drag?.pointer === event.pointerId)
    move(event.clientX - drag.x, event.clientY - drag.y);
}
function pointerEnd() {
  drag = undefined;
}
function keydown(event: KeyboardEvent) {
  if (event.isComposing || event.ctrlKey || event.metaKey || event.altKey)
    return;
  switch (event.key) {
    case "ArrowLeft":
      step(-1);
      break;
    case "ArrowRight":
      step(1);
      break;
    case "+":
    case "=":
      scale(0.25);
      break;
    case "-":
      scale(-0.25);
      break;
    case "0":
      fit();
      break;
    default:
      return;
  }
  event.preventDefault();
}
</script>
<template>
  <Dialog v-model:open="open">
    <DialogLayout
      class="h-[88dvh] sm:max-w-[92vw]"
      @keydown="keydown"
      @close-auto-focus="!open && emit('closed')"
    >
      <DialogHeader class="min-w-0 pr-7">
        <DialogTitle class="truncate">{{
          current.alt || "图片预览"
        }}</DialogTitle>
        <DialogDescription class="tabular-nums"
          >第 {{ index + 1 }} / {{ images.length }} 张 · 放大后可拖动，按 0
          适屏</DialogDescription
        >
      </DialogHeader>
      <div
        ref="viewport"
        class="min-h-0 min-w-0 flex-1 touch-none overflow-hidden"
        @pointerdown="pointerDown"
        @pointermove="pointerMove"
        @lostpointercapture="pointerEnd"
        @contextmenu.prevent
        @dragstart.prevent
      >
        <svg
          class="size-full"
          role="img"
          :aria-label="current.alt || '正文图片'"
        >
          <image
            :href="current.src"
            :width="w"
            :height="h"
            :x="-w / 2"
            :y="-h / 2"
            :transform="
              'translate(' +
              (width / 2 + x) +
              ' ' +
              (height / 2 + y) +
              ') rotate(' +
              rotation +
              ') scale(' +
              zoom +
              ')'
            "
            preserveAspectRatio="xMidYMid meet"
          />
        </svg>
      </div>
      <DialogFooter
        class="flex-row flex-wrap items-center justify-center sm:justify-center"
      >
        <ButtonGroup v-if="images.length > 1" aria-label="切换图片">
          <IconButton label="上一张" @click="step(-1)"
            ><ChevronLeft
          /></IconButton>
          <IconButton label="下一张" @click="step(1)"
            ><ChevronRight
          /></IconButton>
        </ButtonGroup>
        <ButtonGroup aria-label="缩放图片">
          <IconButton label="缩小" :disabled="zoom <= 1" @click="scale(-0.25)"
            ><Minus
          /></IconButton>
          <span
            class="w-14 self-center text-center text-sm tabular-nums"
            role="status"
            >{{ zoom * 100 }}%</span
          >
          <IconButton label="放大" :disabled="zoom >= 5" @click="scale(0.25)"
            ><Plus
          /></IconButton>
          <IconButton label="适应窗口" @click="fit"><Maximize /></IconButton>
        </ButtonGroup>
        <ButtonGroup aria-label="旋转图片">
          <IconButton label="逆时针旋转" @click="rotation -= 90"
            ><RotateCcw
          /></IconButton>
          <IconButton label="顺时针旋转" @click="rotation += 90"
            ><RotateCw
          /></IconButton>
        </ButtonGroup>
      </DialogFooter>
    </DialogLayout>
  </Dialog>
</template>
