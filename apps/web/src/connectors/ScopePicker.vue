<script setup lang="ts">
import { computed, ref } from "vue";
import {
  Book,
  Building2,
  ChevronDown,
  ChevronRight,
  Folder,
  Minus,
  Check,
} from "@lucide/vue";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import { Button } from "@/components/ui/button";
import { FieldDescription, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Separator } from "@/components/ui/separator";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { useSpaces } from "@/spaces/context";
import {
  permissions,
  type Connection,
  type Overview,
  type Location,
} from "./types";
import {
  key,
  target,
  covers,
  locationName,
  locate,
  readOnly,
  recording,
} from "./routing";
const props = defineProps<{ data: Overview }>();
const draft = defineModel<Connection>({ required: true });
const { user } = useSpaces();
const query = ref("");
const groups = computed(() => {
  const spaces = new Map<
    string,
    { id: string; name: string; books: Map<string, Location[]> }
  >();
  for (const item of props.data.locations) {
    const space = spaces.get(item.spaceId) ?? {
      id: item.spaceId,
      name: item.spaceName,
      books: new Map<string, Location[]>(),
    };
    const books = space.books.get(item.bookId) ?? [];
    books.push(item);
    space.books.set(item.bookId, books);
    spaces.set(item.spaceId, space);
  }
  return [...spaces.values()]
    .map((s) => ({
      ...s,
      books: [...s.books.values()]
        .map((entries) => ({
          root: entries.find((x) => !x.parentId),
          entries,
          folders: entries.filter((l) => l.parentId && matches(l)),
        }))
        .filter((b) => b.root && (matches(b.root) || b.folders.length)),
    }))
    .filter((s) => s.books.length);
});
function matches(l: Location) {
  return locationName(l)
    .toLowerCase()
    .includes(query.value.trim().toLowerCase());
}
function selected(l: Location) {
  return draft.value.scopes.some((s) => key(s) === key(l));
}
function inherited(l: Location) {
  return draft.value.scopes.some((s) => key(s) !== key(l) && covers(s, l));
}
function state(l: Location) {
  if (selected(l) || inherited(l)) return true;
  return chosen.value.some((s) => covers(l, s)) ? "indeterminate" : false;
}
const chosen = computed(() =>
  draft.value.scopes
    .map((s) => locate(props.data, s))
    .filter((s): s is Location => !!s),
);
function toggle(l: Location, on: boolean) {
  let next = draft.value.scopes.filter((s) => key(s) !== key(l));
  if (on) {
    // 勾选整个文集或目录时，仅保存上级授权，避免取消后下级意外继续开放。
    next = next.filter((s) => {
      const found = locate(props.data, s);
      return !found || !covers(l, found);
    });
    next.push(target(l));
  }
  draft.value.scopes = next;
}
function spaceState(id: string) {
  const roots = props.data.locations.filter(
    (l) => l.spaceId === id && !l.parentId,
  );
  return roots.length && roots.every(selected)
    ? true
    : chosen.value.some((s) => s.spaceId === id)
      ? "indeterminate"
      : false;
}
function selectSpace(id: string, on: boolean) {
  const others = draft.value.scopes.filter((s) => s.spaceId !== id);
  draft.value.scopes = on
    ? [
        ...others,
        ...props.data.locations
          .filter((l) => l.spaceId === id && !l.parentId)
          .map(target),
      ]
    : others;
}
function available(k: string) {
  return (chosen.value.length ? chosen.value : props.data.locations).some((l) =>
    l.permissions.includes(k),
  );
}
const preset = ref("custom");
function matchingPreset() {
  for (const [name, list] of [
    ["read", readOnly],
    ["record", recording],
  ] as const)
    if (
      list.length === draft.value.permissions.length &&
      list.every((p) => draft.value.permissions.includes(p))
    )
      return name;
  return "custom";
}
preset.value = matchingPreset();
function choose(v: string | number) {
  preset.value = String(v);
  if (v !== "custom")
    draft.value.permissions = (v === "record" ? recording : readOnly).filter(
      available,
    );
}
function click(k: string, on: boolean) {
  preset.value = "custom";
  draft.value.permissions = on
    ? [...draft.value.permissions, k]
    : draft.value.permissions.filter((p) => p !== k);
}
</script>
<template>
  <div class="grid min-w-0 gap-6 md:grid-cols-2">
    <section class="grid min-w-0 content-start gap-3">
      <h3 class="font-semibold">允许访问哪些内容</h3>
      <Input
        v-model="query"
        placeholder="搜索文集或目录"
        aria-label="搜索文集或目录"
      />
      <FieldDescription
        >选择空间将授权当前可选文集。选择文集或目录包含以后新增的下级内容。</FieldDescription
      >
      <FieldDescription v-if="!groups.length">{{
        data.locations.length
          ? "没有匹配的位置。"
          : "暂无可授权位置，请检查空间策略和文集权限。"
      }}</FieldDescription>
      <Collapsible
        v-for="space in groups"
        :key="space.id"
        :default-open="true"
        v-slot="{ open }"
      >
        <div class="flex items-center gap-2">
          <CollapsibleTrigger as-child
            ><Button
              size="icon-xs"
              variant="ghost"
              :aria-label="'展开或收起' + space.name"
              ><ChevronDown v-if="open" /><ChevronRight v-else /></Button
          ></CollapsibleTrigger>
          <Checkbox
            :disabled="!!query.trim()"
            :model-value="spaceState(space.id)"
            :aria-label="'授权当前可选文集 · ' + space.name"
            @update:model-value="selectSpace(space.id, $event === true)"
            ><Minus v-if="spaceState(space.id) === 'indeterminate'" /><Check
              v-else
          /></Checkbox>
          <Building2 class="size-4 shrink-0" /><span class="truncate text-sm">{{
            space.name
          }}</span>
        </div>
        <CollapsibleContent class="grid gap-2 pt-2 pl-4">
          <Collapsible
            v-for="b in space.books"
            :key="b.root!.bookId"
            :default-open="true"
            v-slot="{ open: expanded }"
          >
            <div class="flex items-center gap-2">
              <CollapsibleTrigger as-child
                ><Button
                  size="icon-xs"
                  variant="ghost"
                  :disabled="!b.folders.length"
                  :aria-label="'展开或收起' + b.root!.bookName"
                  ><ChevronDown v-if="expanded" /><ChevronRight
                    v-else /></Button
              ></CollapsibleTrigger>
              <FieldLabel class="min-w-0"
                ><Checkbox
                  :model-value="state(b.root!)"
                  @update:model-value="toggle(b.root!, $event === true)"
                  ><Minus v-if="state(b.root!) === 'indeterminate'" /><Check
                    v-else
                /></Checkbox>
                <Book class="size-4 shrink-0" /><span class="wrap-anywhere"
                  >{{ b.root!.bookName
                  }}{{ b.root!.archived ? "（已归档，只读）" : "" }}</span
                ></FieldLabel
              >
            </div>
            <CollapsibleContent
              v-if="b.folders.length"
              class="grid gap-3 py-3 pl-8"
            >
              <FieldLabel
                v-for="folder in b.folders"
                :key="key(folder)"
                class="min-w-0"
                ><Checkbox
                  :model-value="state(folder)"
                  :disabled="inherited(folder)"
                  @update:model-value="toggle(folder, $event === true)"
                  ><Minus v-if="state(folder) === 'indeterminate'" /><Check
                    v-else
                /></Checkbox>
                <Folder class="size-4 shrink-0" /><span class="wrap-anywhere"
                  >{{ folder.path
                  }}{{ inherited(folder) ? "（继承上级）" : "" }}</span
                ></FieldLabel
              >
            </CollapsibleContent>
          </Collapsible>
        </CollapsibleContent>
      </Collapsible>
      <Button
        v-if="draft.scopes.length"
        size="sm"
        variant="outline"
        class="w-fit"
        @click="draft.scopes = []"
        >清空已选范围</Button
      >
    </section>
    <section class="grid min-w-0 content-start gap-3">
      <h3 class="font-semibold">允许哪些操作</h3>
      <Tabs :model-value="preset" @update:model-value="choose"
        ><TabsList class="w-full" aria-label="权限预设"
          ><TabsTrigger value="read">只读</TabsTrigger
          ><TabsTrigger value="record">记录问题</TabsTrigger
          ><TabsTrigger value="custom">自定义</TabsTrigger></TabsList
        ></Tabs
      >
      <template v-for="(label, k) in permissions" :key="k">
        <Separator v-if="k === 'folder'" />
        <FieldLabel
          ><Checkbox
            :model-value="draft.permissions.includes(k)"
            :disabled="!available(k) && !draft.permissions.includes(k)"
            @update:model-value="click(k, $event === true)"
          />{{ label }}
          <span class="text-muted-foreground text-xs" v-if="!available(k)"
            >策略或角色限制</span
          >
          <span
            v-else-if="['update', 'submit', 'publish'].includes(k)"
            class="text-muted-foreground text-xs"
            >需逐次确认</span
          >
        </FieldLabel>
      </template>
      <FieldDescription v-if="draft.permissions.includes('read')"
        >授权范围内的正文可能返回给外部助手。</FieldDescription
      >
      <FieldDescription v-if="!draft.permissions.includes('search')"
        >未授权搜索，无法检查已有文章。</FieldDescription
      >
      <FieldDescription
        v-if="
          draft.permissions.some((p) => !readOnly.includes(p)) &&
          chosen.some((s) => s.spaceId !== user.id)
        "
        >保存后，文集编辑成员就能看到草稿。</FieldDescription
      >
    </section>
  </div>
</template>
