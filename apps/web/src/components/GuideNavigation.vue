<script setup lang="ts">
import { BookOpen, ChevronLeft, ChevronRight } from "@lucide/vue";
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
          <ChevronLeft aria-hidden="true" />上一篇
          <span class="hidden truncate @lg:block"
            >· {{ links.previous.title }}</span
          >
        </Button>
      </div>
      <Button
        as="a"
        variant="link"
        size="sm"
        :href="links.home.href"
        :data-guest-doc="links.home.guestId"
      >
        <BookOpen class="hidden @sm:block" aria-hidden="true" />返回手册
      </Button>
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
          下一篇<span class="hidden truncate @lg:block"
            >· {{ links.next.title }}</span
          >
          <ChevronRight aria-hidden="true" />
        </Button>
      </div>
    </div>
  </nav>
</template>
