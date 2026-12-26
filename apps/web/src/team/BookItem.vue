<script setup lang="ts">
import { useSpaces } from "@/spaces/context";
import { Copy } from "@lucide/vue";
import { computed } from "vue";
import {
  BookText,
  Building2,
  Download,
  Ellipsis,
  LockKeyhole,
  Pin,
  PinOff,
  RotateCcw,
  Settings,
  Share2,
  Star,
  Users,
} from "@lucide/vue";
import type { Book } from "@/api";
import IconButton from "@/components/IconButton.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardDescription } from "@/components/ui/card";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { canManageShares } from "@/share/adminApi";
import { roles, scopeNames } from "./team";
const { current: space } = useSpaces();

const props = defineProps<{ book: Book; blocked: boolean; compact: boolean }>();
const emit = defineEmits<{
  open: [];
  settings: [];
  share: [];
  copy: [];
  export: [];
  quick: [action: "starred" | "pinned" | "restore"];
}>();
const scopeIcons = { private: LockKeyhole, members: Users, team: Building2 };

// 回收站只展示书名，不能保留可点击的打开入口。
const titleAction = computed(() =>
  props.book.deleted
    ? {}
    : {
        variant: "ghost" as const,
        disabled: props.blocked,
        "aria-label": "打开文集 " + props.book.name,
        onClick: () => emit("open"),
      },
);
</script>

<template>
  <component
    :is="compact ? 'article' : Card"
    class="grid min-w-0 grid-cols-[minmax(0,1fr)_auto] items-center"
    :class="
      compact
        ? 'gap-x-3 gap-y-1 py-3 @min-[44rem]:grid-cols-[minmax(0,1fr)_auto_auto] @min-[44rem]:gap-x-6'
        : 'min-h-36 grid-rows-[auto_1fr_auto] gap-x-2 gap-y-3 p-4'
    "
  >
    <div class="col-start-1 row-start-1 min-w-0">
      <h3>
        <component
          :is="book.deleted ? 'span' : Button"
          v-bind="titleAction"
          class="-ml-2 flex h-auto min-h-8 min-w-0 max-w-full items-center justify-start px-2 py-1 text-left"
        >
          <span class="flex min-w-0 items-center gap-2">
            <BookText
              v-if="!compact"
              class="size-5 shrink-0 text-primary"
              aria-hidden="true"
            />
            <span
              class="line-clamp-2 leading-snug font-semibold wrap-anywhere whitespace-normal"
              :class="compact ? 'text-[15px]' : 'text-base'"
              :title="book.name"
              >{{ book.name }}</span
            >
          </span>
        </component>
      </h3>
      <p
        v-if="!compact && book.group"
        class="truncate pl-7 text-xs text-muted-foreground"
        :title="book.group"
      >
        <span class="sr-only">分组</span>{{ book.group }}
      </p>
    </div>
    <div
      class="col-start-2 row-start-1 flex items-center justify-end"
      :class="compact ? '@min-[44rem]:col-start-3' : 'self-start'"
    >
      <template v-if="!book.deleted">
        <IconButton
          :disabled="blocked"
          :aria-pressed="book.starred"
          :label="book.starred ? '取消收藏' : '收藏文集'"
          :aria-label="(book.starred ? '取消收藏 ' : '收藏文集 ') + book.name"
          @click="$emit('quick', 'starred')"
        >
          <Star :fill="book.starred ? 'currentColor' : 'none'" />
        </IconButton>
        <DropdownMenu>
          <Tooltip>
            <TooltipTrigger as-child>
              <DropdownMenuTrigger as-child :disabled="blocked">
                <Button
                  variant="ghost"
                  size="icon-sm"
                  :disabled="blocked"
                  :aria-label="book.name + '的更多操作'"
                >
                  <Ellipsis />
                </Button>
              </DropdownMenuTrigger>
            </TooltipTrigger>
            <TooltipContent>更多操作</TooltipContent>
          </Tooltip>
          <DropdownMenuContent align="end" class="w-40">
            <DropdownMenuItem
              :disabled="blocked"
              @select="$emit('quick', 'pinned')"
            >
              <PinOff v-if="book.pinned" /><Pin v-else />{{
                book.pinned ? "取消置顶" : "置顶文集"
              }}
            </DropdownMenuItem>
            <DropdownMenuItem :disabled="blocked" @select="$emit('settings')"
              ><Settings />文集设置</DropdownMenuItem
            >
            <DropdownMenuSeparator />
            <DropdownMenuItem
              v-if="canManageShares(book)"
              :disabled="blocked"
              @select="$emit('share')"
              ><Share2 />分享管理</DropdownMenuItem
            >
            <DropdownMenuItem
              v-if="space.personal"
              :disabled="blocked"
              @select="$emit('copy')"
              ><Copy />复制到团队</DropdownMenuItem
            >
            <DropdownMenuItem
              v-if="space.allowExport"
              :disabled="blocked"
              @select="$emit('export')"
              ><Download />导出文集</DropdownMenuItem
            >
          </DropdownMenuContent>
        </DropdownMenu>
      </template>
      <Button
        v-else-if="book.role === 'owner'"
        size="sm"
        variant="outline"
        :aria-label="'恢复文集 ' + book.name"
        :disabled="blocked"
        @click="$emit('quick', 'restore')"
      >
        <RotateCcw />恢复
      </Button>
    </div>
    <CardDescription
      v-if="book.description"
      :title="book.description"
      :class="
        compact
          ? 'col-span-full row-start-2 truncate @min-[44rem]:col-span-1'
          : 'col-span-full row-start-2 line-clamp-2 self-start leading-relaxed wrap-anywhere'
      "
    >
      {{ book.description }}
    </CardDescription>
    <div
      class="col-span-full flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground"
      :class="
        compact
          ? '@min-[44rem]:col-span-1 @min-[44rem]:col-start-2 @min-[44rem]:row-start-1 @min-[44rem]:gap-x-6'
          : 'row-start-3 self-end'
      "
    >
      <span
        v-if="compact && book.group"
        class="max-w-32 truncate"
        :title="book.group"
      >
        <span class="sr-only">分组</span>{{ book.group }}
      </span>
      <Badge v-if="!compact" variant="secondary">{{ roles[book.role] }}</Badge>
      <StatusBadge v-if="book.archived">已归档</StatusBadge>
      <StatusBadge v-if="book.externalShares" tone="info"
        >已有外部分享</StatusBadge
      ><span v-if="book.review">发布审核</span>
      <span v-if="compact">{{ roles[book.role] }}</span>
      <span
        :class="
          compact
            ? '@min-[44rem]:w-20'
            : 'ml-auto inline-flex items-center gap-1'
        "
      >
        <component
          v-if="!compact"
          :is="scopeIcons[book.visibility]"
          class="size-3.5"
          aria-hidden="true"
        />
        {{ space.personal ? "个人私有" : scopeNames[book.visibility] }}
      </span>
    </div>
  </component>
</template>
