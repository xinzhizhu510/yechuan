<script setup lang="ts">
import { computed, ref } from "vue";
import {
  Home,
  Building2,
  Pin,
  PinOff,
  Plus,
  Settings,
  UserRoundPlus,
} from "@lucide/vue";
import { ScrollArea } from "@/components/ui/scroll-area";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyTitle,
} from "@/components/ui/empty";
import { Badge } from "@/components/ui/badge";
import {
  Card,
  CardContent,
  CardDescription,
  CardTitle,
  CardHeader,
} from "@/components/ui/card";
import IconButton from "@/components/IconButton.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { toast } from "@/lib/feedback";
import { useSubmit } from "@/team/team";
import { go, useSpaces } from "./context";
import { spacesApi, roleNames, statusNames, type Space } from "./api";
const { current, directory, ordered, switchTo, refresh } = useSpaces();
const keyword = ref("");
const list = computed(() =>
  ordered.value.filter((item) =>
    (item.name + " " + item.code)
      .toLowerCase()
      .includes(keyword.value.trim().toLowerCase()),
  ),
);
const { busy, submit } = useSubmit();
function change(space: Space, action: "pinned" | "isDefault" | "restore") {
  void submit(async (signal) => {
    const restore = action === "restore";
    const data =
      action === "restore" ? { action } : { [action]: !space[action] };
    await spacesApi.update(
      space.id,
      restore ? "lifecycle" : "preference",
      data,
      signal,
    );
    if (signal.aborted) return;
    toast.success(restore ? "已提交恢复申请" : "空间偏好已保存");
    await refresh();
  });
}
</script>
<template>
  <div class="flex shrink-0 flex-wrap items-center gap-2">
    <Input
      type="search"
      v-model="keyword"
      placeholder="搜索空间名称或团队编号"
      aria-label="查找已加入的空间"
      class="mr-auto max-w-sm flex-1 basis-56"
    />
    <Button variant="outline" @click="go('#teams/join')"
      ><UserRoundPlus />加入团队</Button
    >
    <Button v-if="directory.canCreateTeam" @click="go('#teams/new')"
      ><Plus />创建团队</Button
    >
  </div>
  <ScrollArea
    viewport-label="我的团队"
    class="-m-1 min-h-0 min-w-0 flex-1 overflow-hidden [&>[data-slot=scroll-area-viewport]]:overscroll-contain"
  >
    <div
      class="grid grid-cols-[repeat(auto-fill,minmax(min(100%,22rem),1fr))] gap-4 p-1"
    >
      <Card v-for="s in list" :key="s.id" class="min-w-0">
        <CardHeader>
          <CardTitle class="flex min-h-6 min-w-0 items-center gap-2">
            <Home v-if="s.personal" class="size-5" /><span v-else-if="s.icon">{{
              s.icon
            }}</span
            ><Building2 v-else class="size-5" />
            <span class="min-w-0 flex-1 truncate" :title="s.name">{{
              s.name
            }}</span>
            <Badge v-if="s.isDefault" variant="secondary">默认</Badge>
            <StatusBadge v-if="current.id === s.id" tone="success"
              >当前</StatusBadge
            >
            <StatusBadge v-else-if="s.status !== 'active'">{{
              statusNames[s.status]
            }}</StatusBadge>
          </CardTitle>
          <CardDescription>{{
            s.personal ? "仅本人管理" : s.code + " · " + roleNames[s.role]
          }}</CardDescription>
        </CardHeader>
        <CardContent class="mt-auto flex flex-wrap items-center gap-2">
          <template v-if="s.status === 'active'">
            <Button size="sm" :disabled="busy" @click="switchTo(s.id, '')"
              >进入工作台</Button
            >
            <Button
              size="sm"
              variant="outline"
              :disabled="busy"
              @click="change(s, 'isDefault')"
              >{{ s.isDefault ? "取消默认" : "设为默认" }}</Button
            >
            <IconButton
              v-if="!s.personal"
              :label="s.pinned ? '取消置顶' : '置顶团队'"
              :disabled="busy"
              @click="change(s, 'pinned')"
              ><PinOff v-if="s.pinned" /><Pin v-else
            /></IconButton>
            <IconButton
              :label="s.personal ? '个人空间设置' : '团队设置'"
              :disabled="busy"
              @click="switchTo(s.id, '#space')"
              ><Settings
            /></IconButton>
          </template>
          <Button
            v-else-if="s.status === 'dissolved'"
            size="sm"
            :disabled="s.restoreRequested || busy"
            @click="change(s, 'restore')"
            >{{ s.restoreRequested ? "已申请恢复" : "申请恢复团队" }}</Button
          >
          <p v-else class="text-sm text-muted-foreground">
            请联系平台管理员处理。
          </p>
        </CardContent>
      </Card>
      <Empty v-if="!list.length" class="col-span-full" role="status">
        <EmptyHeader>
          <EmptyTitle>没有匹配的空间</EmptyTitle>
          <EmptyDescription>试试其他空间名称或团队编号。</EmptyDescription>
        </EmptyHeader>
        <Button
          v-if="keyword"
          type="button"
          variant="outline"
          size="sm"
          @click="keyword = ''"
          >清空搜索</Button
        >
      </Empty>
    </div>
  </ScrollArea>
</template>
