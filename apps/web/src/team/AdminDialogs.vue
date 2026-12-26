<script setup lang="ts">
import { defineAsyncComponent, ref, watch } from "vue";
import type { User } from "@/api";

const props = defineProps<{
  user: User;
  adminPage?: "users" | "storage";
  migrationId?: string;
}>();
const emit = defineEmits<{
  adminPage: [];
  migration: [id?: string, replace?: boolean];
  recheck: [];
}>();
const Users = defineAsyncComponent(() => import("./Users.vue"));

const StorageDialog = defineAsyncComponent(() => import("./StorageDialog.vue"));
const usersUsed = ref(false),
  usersOpen = ref(false);
const storageUsed = ref(false),
  storageOpen = ref(false);
watch(
  [() => props.adminPage, () => props.user.admin],
  ([page, allowed]) => {
    usersOpen.value = allowed && page === "users";
    storageOpen.value = allowed && page === "storage";
    if (usersOpen.value) usersUsed.value = true;
    if (storageOpen.value) storageUsed.value = true;
  },
  { immediate: true },
);
// 浏览器历史也会触发关闭，只有从弹窗主动退出才通知路由。
watch(usersOpen, (show, previous) => {
  if (!show && previous && props.adminPage === "users") emit("adminPage");
});
watch(storageOpen, (show, previous) => {
  if (!show && previous && props.adminPage === "storage") emit("adminPage");
});
</script>
<template>
  <Users :user="user" v-if="user.admin && usersUsed" v-model:open="usersOpen" />
  <StorageDialog
    v-if="user.admin && storageUsed"
    v-model:open="storageOpen"
    @recheck="emit('recheck')"
    :migration-id="migrationId"
    @migration="(id, replace) => emit('migration', id, replace)"
  />
</template>
