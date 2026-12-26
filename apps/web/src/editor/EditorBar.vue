<script setup lang="ts">
import {
  Undo2,
  Redo2,
  ChevronDown,
  Plus,
  ListTree,
  Sparkles,
} from "@lucide/vue";
import IconButton from "@/components/IconButton.vue";
import { Button } from "@/components/ui/button";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { Separator } from "@/components/ui/separator";
import { ScrollArea } from "@/components/ui/scroll-area";
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuGroup,
} from "@/components/ui/dropdown-menu";
import { paragraphs, groups, more, type Action } from "./tools";
import { codeLanguages } from "@/lib/codeHighlight";
import FormatCodeButton from "./FormatCodeButton.vue";
defineProps<{
  disabled: boolean;
  stale: boolean;
  undo: boolean;
  redo: boolean;
  level: number;
  codeContext?: "block" | "selection";
  formatting: boolean;
  showOutline: boolean;
  assistantOpen: boolean;
  assistantUndo: boolean;
}>();
const emit = defineEmits<{
  run: [action: Action, language?: string];
  outline: [];
  assist: [];
}>();
let selected = false;
function select(id: Action, language?: string) {
  selected = true;
  emit("run", id, language);
}
function restoreFocus(event: Event) {
  // 选中命令后焦点交给正文或新弹窗，用 Esc 取消时由菜单恢复到触发按钮。
  if (selected) event.preventDefault();
  selected = false;
}
</script>
<template>
  <div class="flex items-center gap-1 px-2 py-1 md:px-4">
    <ScrollArea
      orientation="horizontal"
      class="min-w-0 flex-1"
      :viewport-tabindex="-1"
    >
      <div
        role="toolbar"
        aria-label="Markdown 格式"
        class="flex w-max min-w-full items-center"
        @mousedown.prevent
      >
        <IconButton
          :label="assistantUndo ? '撤销助手采纳' : '撤销'"
          :disabled="disabled || (!undo && !assistantUndo)"
          @click="emit('run', 'undo')"
          ><Undo2
        /></IconButton>
        <IconButton
          label="重做"
          :disabled="disabled || !redo"
          @click="emit('run', 'redo')"
          ><Redo2
        /></IconButton>
        <Separator orientation="vertical" class="mx-1 h-5" />
        <FormatCodeButton
          v-if="codeContext"
          :block="codeContext === 'block'"
          :busy="formatting"
          :disabled="disabled"
          @run="emit('run', 'formatCode')"
        />
        <DropdownMenu v-else
          ><DropdownMenuTrigger as-child
            ><Button
              variant="ghost"
              size="sm"
              :disabled="disabled"
              class="w-29"
              aria-label="段落格式"
              >{{ paragraphs[level].name }}<ChevronDown /></Button
          ></DropdownMenuTrigger>
          <DropdownMenuContent align="start" @close-auto-focus="restoreFocus"
            ><DropdownMenuGroup>
              <DropdownMenuItem
                v-for="t in paragraphs"
                :key="t.id"
                @select="select(t.id)"
                ><component :is="t.icon" />{{ t.name }}</DropdownMenuItem
              >
            </DropdownMenuGroup></DropdownMenuContent
          ></DropdownMenu
        >
        <template v-for="group in groups" :key="group[0].id">
          <Separator orientation="vertical" class="mx-1 h-5" />
          <template v-for="t in group" :key="t.id">
            <IconButton
              :label="
                t.id === 'mermaid' && codeContext === 'block'
                  ? '将代码块标为流程图'
                  : t.name
              "
              :disabled="
                disabled ||
                (stale && t.id === 'image') ||
                (codeContext === 'block' && t.id === 'fence')
              "
              @click="emit('run', t.id)"
              ><component :is="t.icon"
            /></IconButton>
            <DropdownMenu v-if="t.id === 'fence'">
              <Tooltip>
                <TooltipTrigger as-child>
                  <DropdownMenuTrigger as-child :disabled="disabled">
                    <Button
                      type="button"
                      size="icon-xs"
                      variant="ghost"
                      aria-label="选择代码语言"
                      :disabled="disabled"
                    >
                      <ChevronDown />
                    </Button>
                  </DropdownMenuTrigger>
                </TooltipTrigger>
                <TooltipContent>选择代码语言</TooltipContent>
              </Tooltip>
              <DropdownMenuContent
                align="start"
                @close-auto-focus="restoreFocus"
              >
                <DropdownMenuGroup>
                  <DropdownMenuItem
                    v-for="item in codeLanguages"
                    :key="item.id"
                    @select="select('fence', item.id)"
                  >
                    {{ item.label }}
                  </DropdownMenuItem>
                </DropdownMenuGroup>
              </DropdownMenuContent>
            </DropdownMenu>
          </template>
        </template>
      </div>
    </ScrollArea>
    <IconButton
      v-if="showOutline"
      label="打开大纲、评论和属性"
      aria-haspopup="dialog"
      @click="emit('outline')"
      ><ListTree
    /></IconButton>
    <DropdownMenu
      ><Tooltip
        ><TooltipTrigger as-child>
          <DropdownMenuTrigger as-child :disabled="disabled">
            <Button
              size="icon-sm"
              variant="ghost"
              aria-label="更多编辑命令"
              :disabled="disabled"
              ><Plus
            /></Button>
          </DropdownMenuTrigger> </TooltipTrigger
        ><TooltipContent>更多编辑命令</TooltipContent></Tooltip
      >
      <DropdownMenuContent align="end" @close-auto-focus="restoreFocus"
        ><DropdownMenuGroup>
          <DropdownMenuItem
            v-for="t in more"
            :key="t.id"
            :disabled="stale && (t.id === 'attach' || t.id === 'docLink')"
            @select="select(t.id)"
            ><component :is="t.icon" />{{ t.name }}</DropdownMenuItem
          >
        </DropdownMenuGroup></DropdownMenuContent
      ></DropdownMenu
    >
    <Button
      type="button"
      :variant="assistantOpen ? 'secondary' : 'ghost'"
      size="sm"
      aria-label="AI 助手"
      :aria-expanded="assistantOpen"
      :disabled="disabled || stale"
      @mousedown.prevent
      @click="emit('assist')"
    >
      <Sparkles class="text-primary" /><span class="max-sm:sr-only"
        >AI 助手</span
      >
    </Button>
  </div>
  <Separator />
</template>
