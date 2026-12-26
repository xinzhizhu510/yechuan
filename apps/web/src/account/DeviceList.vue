<script setup lang="ts">
import { ref, shallowRef, onMounted } from "vue";
import { LogOut, Monitor } from "@lucide/vue";
import { toast } from "@/lib/feedback";
import { ApiError, message, transientFailure, writeResultUnknown } from "@/api";
import { identityApi, type Device } from "./api";
import { useSubmit } from "@/team/team";
import LoadError from "@/components/LoadError.vue";
import PageColumn from "@/components/PageColumn.vue";
import { Empty, EmptyDescription } from "@/components/ui/empty";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Skeleton } from "@/components/ui/skeleton";
import { FieldDescription } from "@/components/ui/field";
import { Separator } from "@/components/ui/separator";
import { ScrollArea } from "@/components/ui/scroll-area";
const devices = shallowRef<Device[]>([]);
const outdated = ref(false);
const loadError = ref("");
let reading = false;
const { busy, submit } = useSubmit((e) => {
  const denied = e instanceof ApiError && [401, 403].includes(e.status);
  if (denied || (reading && (!devices.value.length || !transientFailure(e)))) {
    devices.value = [];
    loadError.value = message(e);
    outdated.value = false;
    return;
  }
  if (
    !reading &&
    !writeResultUnknown(e) &&
    !(e instanceof ApiError && [404, 409].includes(e.status))
  )
    return toast.error(message(e));
  // 退出请求中断后只允许重新读取设备，避免重复发起退出操作。
  if (!outdated.value) toast.error(message(e));
  outdated.value = true;
});
function load() {
  submit(async (signal) => {
    reading = true;
    loadError.value = "";
    const data = await identityApi.devices(signal);
    if (!signal.aborted) {
      devices.value = data;
      outdated.value = false;
    }
  });
}
function end(id = "") {
  if (outdated.value || loadError.value) return;
  submit(async (signal) => {
    reading = false;
    await identityApi.logoutOthers(id, signal);
    if (signal.aborted) return;
    devices.value = devices.value.filter(
      (device) => device.current || (!!id && device.id !== id),
    );
    toast.success(id ? "该设备已退出登录" : "其他设备已退出登录");
  });
}
onMounted(load);
</script>
<template>
  <section
    class="flex min-h-0 min-w-0 flex-1 flex-col gap-4 [@media(max-height:540px)]:gap-2"
  >
    <PageColumn
      class="flex shrink-0 flex-wrap items-center justify-between gap-2"
    >
      <h2 class="text-base font-medium">登录设备</h2>
      <Button
        v-if="outdated"
        type="button"
        size="sm"
        variant="outline"
        :disabled="busy"
        @click="load"
        >重新加载</Button
      >
      <Button
        v-else
        type="button"
        size="sm"
        variant="outline"
        :disabled="busy || devices.length < 2"
        @click="end()"
        ><LogOut />退出其他设备</Button
      >
    </PageColumn>
    <ScrollArea
      viewport-label="登录设备列表"
      :aria-busy="busy"
      class="min-h-0 min-w-0 flex-1 overflow-hidden [&>[data-slot=scroll-area-viewport]]:overscroll-contain"
    >
      <PageColumn class="grid grid-cols-1 gap-4 pb-1">
        <LoadError v-if="loadError" :error="loadError" @retry="load" />
        <div v-else-if="!devices.length && busy" role="status">
          <span class="sr-only">正在加载设备</span>
          <Skeleton class="h-12" />
        </div>
        <Empty v-else-if="!devices.length" role="status">
          <EmptyDescription>暂无登录设备</EmptyDescription>
        </Empty>
        <template v-for="item in devices" :key="item.id">
          <Separator />
          <div class="flex min-w-0 flex-wrap items-center gap-3 pr-2">
            <Monitor class="size-5" />
            <div class="grid min-w-0 flex-1 basis-40 gap-1">
              <span class="text-sm wrap-anywhere">{{ item.device }}</span>
              <FieldDescription
                >{{
                  new Date(item.startedAt).toLocaleString("zh-CN")
                }}
                登录</FieldDescription
              >
            </div>
            <Badge v-if="item.current" variant="secondary">当前设备</Badge>
            <Button
              type="button"
              size="sm"
              variant="outline"
              v-else
              :disabled="busy || outdated"
              @click="end(item.id)"
              >退出登录</Button
            >
          </div>
        </template>
      </PageColumn>
    </ScrollArea>
  </section>
</template>
