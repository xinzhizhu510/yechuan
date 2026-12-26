<script setup lang="ts">
import { computed } from "vue";
import { UserRound } from "@lucide/vue";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import { avatarFor } from "./avatars";

const props = defineProps<{ avatar: string; name: string }>();
const portrait = computed(() => avatarFor(props.avatar));
// 默认头像只取文字或数字，名字完全由符号组成时使用人像图标。
const initial = computed(() => props.name.match(/[\p{L}\p{Nd}]/u)?.[0]);
</script>

<template>
  <Avatar aria-hidden="true">
    <AvatarImage v-if="portrait.src" :src="portrait.src" alt="" />
    <AvatarFallback>
      <span v-if="initial" class="font-medium text-foreground">{{
        initial
      }}</span>
      <UserRound v-else class="size-1/2 text-muted-foreground" />
    </AvatarFallback>
  </Avatar>
</template>
