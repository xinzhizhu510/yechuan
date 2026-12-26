<script setup lang="ts">
import { BookOpen, ChevronLeft, ChevronRight, ListTree } from "@lucide/vue";
import { Button } from "@/components/ui/button";
import { Separator } from "@/components/ui/separator";
import type { chapterNavigation } from "@/guideNavigation";

defineProps<{ links: NonNullable<ReturnType<typeof chapterNavigation>> }>();
</script>

<template>
  <nav aria-label="手册章节导航" class="not-prose @container mt-8">
    <Separator />
    <div
      class="mt-3 grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-center gap-1"
    >
      <div class="flex min-w-0">
        <Button
          v-if="links.previous"
          as="a"
          variant="link"
          size="sm"
          class="max-w-full min-w-0"
          :href="links.previous.href"
          :data-guest-doc="links.previous.guestId"
          :title="links.previous.title"
          :aria-label="'上一篇 · ' + links.previous.title"
        >
          <ChevronLeft aria-hidden="true" />
          <span class="hidden @min-[17rem]:inline">上一篇</span>
          <span class="hidden truncate @lg:block"
            >· {{ links.previous.title }}</span
          >
        </Button>
      </div>
      <div class="flex flex-col items-center @sm:flex-row">
        <Button
          as="a"
          variant="link"
          size="sm"
          :href="links.home.href"
          :data-guest-doc="links.home.guestId"
          :title="links.home.title"
        >
          <BookOpen class="hidden @sm:block" aria-hidden="true" />
          {{ links.home.label }}
        </Button>
        <Button
          v-if="links.directory"
          as="a"
          variant="link"
          size="sm"
          :href="links.directory.href"
          :data-guest-doc="links.directory.guestId"
          :title="links.directory.title"
        >
          <ListTree class="hidden @sm:block" aria-hidden="true" />
          全部功能
        </Button>
      </div>
      <div class="flex min-w-0 justify-end">
        <Button
          v-if="links.next"
          as="a"
          variant="link"
          size="sm"
          class="max-w-full min-w-0"
          :href="links.next.href"
          :data-guest-doc="links.next.guestId"
          :title="links.next.title"
          :aria-label="'下一篇 · ' + links.next.title"
        >
          <span class="hidden @min-[17rem]:inline">下一篇</span>
          <span class="hidden truncate @lg:block"
            >· {{ links.next.title }}</span
          >
          <ChevronRight aria-hidden="true" />
        </Button>
      </div>
    </div>
  </nav>
</template>
