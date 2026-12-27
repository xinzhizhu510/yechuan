<script setup lang="ts">
import { Plug } from "@lucide/vue";
import { UserRound, Users, Mail, LogOut, ShieldCheck } from "@lucide/vue";
import { Button } from "@/components/ui/button";
import ProfileAvatar from "@/account/ProfileAvatar.vue";
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
} from "@/components/ui/dropdown-menu";
import { useSidebar } from "@/components/ui/sidebar";
import { go, useSpaces } from "./context";
defineProps<{ caption?: string; busy?: boolean }>();
const { user, logout } = useSpaces();
const { setOpenMobile } = useSidebar();
function navigate(route: string) {
  setOpenMobile(false);
  go(route);
}
</script>
<template>
  <DropdownMenu>
    <DropdownMenuTrigger as-child>
      <Button
        variant="ghost"
        class="h-auto min-w-0 flex-1 justify-start px-1"
        aria-label="账号菜单"
        :disabled="busy"
      >
        <ProfileAvatar
          :avatar="user.avatar"
          :name="user.nickname || user.name"
        />
        <span class="min-w-0 truncate text-left"
          ><span class="block truncate">{{ user.nickname || user.name }}</span>
          <span
            v-if="caption"
            class="block truncate text-xs text-muted-foreground"
            >{{ caption }}</span
          ></span
        >
      </Button>
    </DropdownMenuTrigger>
    <DropdownMenuContent side="top" align="start" class="w-56">
      <DropdownMenuLabel class="truncate" :title="user.name">{{
        user.name
      }}</DropdownMenuLabel>
      <DropdownMenuSeparator />
      <DropdownMenuItem @select="navigate('#account')"
        ><UserRound />个人资料与账号安全</DropdownMenuItem
      >
      <DropdownMenuItem @select="navigate('#account/connectors')"
        ><Plug />外部助手接入</DropdownMenuItem
      >
      <DropdownMenuItem @select="navigate('#teams')"
        ><Users />我的团队</DropdownMenuItem
      >
      <DropdownMenuItem @select="navigate('#teams/invites')"
        ><Mail />收到的邀请</DropdownMenuItem
      >
      <DropdownMenuItem v-if="user.admin" @select="navigate('#admin/settings')"
        ><ShieldCheck />平台管理</DropdownMenuItem
      >
      <DropdownMenuSeparator />
      <DropdownMenuItem @select="logout()"><LogOut />退出登录</DropdownMenuItem>
    </DropdownMenuContent>
  </DropdownMenu>
</template>
