<script setup lang="ts">
import { computed, ref, useId, watch } from "vue";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Separator } from "@/components/ui/separator";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import DialogBody from "@/components/DialogBody.vue";
import MarkdownBody from "@/components/MarkdownBody.vue";
import {
  draftChanges,
  renderDraftPreview,
  sourcePages,
  type DraftText,
} from "./diff";

const props = defineProps<{
  before: DraftText;
  after: DraftText;
  redactionCount: number;
  navigate?: boolean;
  publication?: boolean;
}>();
const scope = useId();
const position = ref(0);
const leftLabel = computed(() =>
  props.publication ? "当前发布版" : props.navigate ? "当前草稿" : "原稿",
);
const rightLabel = computed(() =>
  props.publication ? "待发布版" : props.navigate ? "建议稿" : "合并稿",
);
function jump(i: number) {
  position.value = i;
  document
    .getElementById(scope + "-change-" + i)
    ?.scrollIntoView({ block: "nearest" });
}
const active = ref("changes");
const raw = ref(false);
const page = ref(0);
const changes = computed(() => draftChanges(props.before, props.after));
const draft = computed(() =>
  active.value === "before" ? props.before : props.after,
);
const pages = computed(() => sourcePages(draft.value.body));
// 只渲染主动查看的一份正文。超长文本或大量小段落使用分段源码，避免阻塞编辑器。
const long = computed(
  () =>
    draft.value.body.length > 65536 ||
    draft.value.body.split("\n", 2001).length > 2000,
);
const preview = computed(() => renderDraftPreview(draft.value.body, scope));

watch([active, draft], () => {
  page.value = 0;
});
watch(changes, () => {
  active.value = "changes";
  position.value = 0;
});
</script>

<template>
  <Tabs v-model="active" class="@container min-h-0 min-w-0 flex-1 gap-2 p-4">
    <TabsList class="w-full shrink-0" aria-label="核对草稿">
      <TabsTrigger value="changes">差异</TabsTrigger>
      <TabsTrigger value="before">{{ leftLabel }}</TabsTrigger>
      <TabsTrigger value="after">{{ rightLabel }}</TabsTrigger>
    </TabsList>
    <div
      v-if="navigate && active === 'changes' && changes.length"
      class="flex shrink-0 items-center justify-end gap-2"
    >
      <span class="mr-auto text-sm tabular-nums" role="status"
        >{{ position + 1 }} / {{ changes.length }} 处变更</span
      >
      <Button
        size="sm"
        variant="outline"
        :disabled="position === 0"
        @click="jump(position - 1)"
        >上一处</Button
      >
      <Button
        size="sm"
        variant="outline"
        :disabled="position === changes.length - 1"
        @click="jump(position + 1)"
        >下一处</Button
      >
    </div>
    <DialogBody :key="active" class="flex-1">
      <div class="grid min-w-0 grid-cols-1 gap-4 p-1">
        <slot />
        <p v-if="redactionCount" class="text-sm text-muted-foreground">
          正文已脱敏 {{ redactionCount }} 处。对照中已隐藏原值，采纳后将保存为
          <code>*****</code>。
        </p>

        <TabsContent value="changes" class="grid min-w-0 grid-cols-1 gap-3">
          <p class="text-sm text-muted-foreground">
            {{
              changes.length
                ? "以下仅显示变化的内容，可切换到" +
                  leftLabel +
                  "或" +
                  rightLabel +
                  "查看全文。"
                : redactionCount
                  ? "本次仅替换凭据，可切换到合并稿查看结果。"
                  : "标题和正文均无变化。"
            }}
          </p>
          <template v-for="(pair, i) in changes" :key="i">
            <Separator />
            <div
              :id="scope + '-change-' + i"
              class="grid min-w-0 grid-cols-1 gap-4 @min-[540px]:grid-cols-2"
            >
              <div
                v-for="(part, side) in pair"
                :key="side"
                class="grid min-w-0 grid-cols-1 content-start gap-2"
              >
                <div
                  class="flex items-center gap-2 text-xs text-muted-foreground"
                >
                  <Badge :variant="side ? 'secondary' : 'outline'">{{
                    side ? rightLabel : leftLabel
                  }}</Badge>
                  {{
                    part.line === 0
                      ? "标题"
                      : part.line < 0
                        ? "正文"
                        : "正文 · 第 " + part.line + " 行"
                  }}
                </div>
                <p
                  v-if="part.prefix || part.edit || part.suffix"
                  class="font-mono text-sm whitespace-pre-wrap wrap-anywhere"
                >
                  {{ part.prefix
                  }}<ins
                    v-if="side && part.edit"
                    class="bg-primary/15 text-inherit"
                    >{{ part.edit }}</ins
                  ><del
                    v-else-if="part.edit"
                    class="bg-destructive/10 text-inherit"
                    >{{ part.edit }}</del
                  >{{ part.suffix }}
                </p>
                <p v-else class="text-sm text-muted-foreground">此处无内容</p>
                <p v-if="part.cut" class="text-xs text-muted-foreground">
                  改动较长，已省略中间部分。
                </p>
              </div>
            </div>
          </template>
        </TabsContent>
        <TabsContent
          v-for="view in ['before', 'after']"
          :key="view"
          :value="view"
          class="min-w-0"
        >
          <div
            v-if="view === active"
            class="mx-auto grid w-full min-w-0 max-w-3xl grid-cols-1 gap-3"
          >
            <div class="flex flex-wrap items-center justify-between gap-2">
              <h3 class="min-w-0 flex-1 text-lg font-semibold wrap-anywhere">
                {{ draft.title || "未命名文档" }}
              </h3>
              <Button
                v-if="draft.body && !long"
                variant="outline"
                size="sm"
                type="button"
                @click="raw = !raw"
                >{{ raw ? "查看预览" : "查看源码" }}</Button
              >
            </div>
            <p v-if="!draft.body" class="text-sm text-muted-foreground">
              正文为空
            </p>
            <template v-else-if="raw || long">
              <p v-if="long" class="text-sm text-muted-foreground">
                长文采用 Markdown 源码展示。
              </p>
              <div
                v-if="pages.length > 1"
                class="flex flex-wrap items-center gap-2"
              >
                <Button
                  size="sm"
                  variant="outline"
                  type="button"
                  :disabled="!page"
                  @click="page--"
                  >上一段</Button
                >
                <span
                  class="w-20 text-center text-sm tabular-nums"
                  role="status"
                  >{{ page + 1 }} / {{ pages.length }}</span
                >
                <Button
                  size="sm"
                  variant="outline"
                  type="button"
                  :disabled="page >= pages.length - 1"
                  @click="page++"
                  >下一段</Button
                >
              </div>
              <p class="font-mono text-sm whitespace-pre-wrap wrap-anywhere">
                {{ pages[page] }}
              </p>
            </template>
            <article
              v-else
              class="prose prose-neutral dark:prose-invert min-w-0 max-w-none wrap-anywhere"
            >
              <MarkdownBody :content="preview" :allow-copy="false" />
            </article>
          </div>
        </TabsContent></div
    ></DialogBody>
  </Tabs>
</template>
