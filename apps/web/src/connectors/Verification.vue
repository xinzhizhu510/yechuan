<script setup lang="ts">
import { computed, ref, onScopeDispose, onMounted, watch } from "vue";
import { Copy, Eye, EyeOff } from "@lucide/vue";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Field, FieldLabel, FieldDescription } from "@/components/ui/field";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import IconButton from "@/components/IconButton.vue";
import { useSpaces } from "@/spaces/context";
import { toast } from "@/lib/feedback";
import { transientFailure } from "@/api";
import { connectors } from "./api";
import { dateText, limited, locationName, locate } from "./routing";
import type { Connection, Overview } from "./types";
const props = defineProps<{
  data: Overview;
  connection: Connection;
  token: string;
}>();
const emit = defineEmits<{ copied: []; refresh: []; clear: [] }>();
const { user } = useSpaces();
const reveal = ref(false);
const status = ref(props.connection.status === "active" ? "active" : "pending");
const address = location.origin + "/mcp";
// 令牌只由本机环境变量提供，不写入配置、测试指令或浏览器存储。
const config = computed(() =>
  [
    "[mcp_servers.yechuan]",
    "url = " + JSON.stringify(address),
    'bearer_token_env_var = "YECHUAN_MCP_TOKEN"',
  ].join("\n"),
);
const instruction =
  "请检查页川连接，告诉我默认保存位置和可用权限，不要创建文档。";
const help = ref(false);
let mask: number | undefined;
let timer: number | undefined;
let pending: AbortController | undefined;
let alive = true;
function match(data: Overview) {
  const row = data.connections.find((c) => c.id === props.connection.id);
  if (
    !data.policy.enabled ||
    !row ||
    row.version !== props.connection.version ||
    !["pending", "active"].includes(row.status)
  )
    return "changed";
  return row.status;
}
// 切回本页时，即使自动等待已经结束，也必须立即撤下失效的令牌。
watch(
  () => props.data,
  (data) => {
    const latest = match(data);
    if (latest === "pending") return;
    status.value = latest;
    clearTimeout(timer);
    pending?.abort();
    if (latest === "changed") emit("clear");
  },
);
async function copy(text: string, secret = false) {
  try {
    await navigator.clipboard.writeText(text);
    if (!alive) return;
    if (secret) emit("copied");
    toast.success("已复制");
  } catch {
    if (alive) toast.error("请检查浏览器的剪贴板权限，或手动选择并复制。");
  }
}
function toggle() {
  clearTimeout(mask);
  reveal.value = !reveal.value;
  if (reveal.value)
    mask = window.setTimeout(() => (reveal.value = false), 10000);
}
function wait() {
  const deadline = Date.now() + 60000;
  let delay = 1800;
  status.value = "pending";
  async function check() {
    if (Date.now() >= deadline) {
      status.value = "timeout";
      return;
    }
    const { signal } = (pending = new AbortController());
    try {
      const result = await connectors.load(signal);
      if (signal.aborted) return;
      const latest = match(result);
      // 其他设备或轮换后的新凭据不能完成当前令牌的验证。
      if (latest !== "pending") {
        status.value = latest;
        if (latest === "changed") emit("clear");
        emit("refresh");
        return;
      }
      delay = 2400;
    } catch (e) {
      if (signal.aborted) return;
      if (!transientFailure(e)) {
        status.value = "changed";
        emit("clear");
        emit("refresh");
        return;
      }
      delay = Math.min(delay * 2, 10000);
    }
    timer = window.setTimeout(check, delay);
  }
  timer = window.setTimeout(check, delay);
}
onMounted(() => {
  if (status.value === "pending") wait();
});
onScopeDispose(() => {
  alive = false;
  pending?.abort();
  clearTimeout(timer);
  clearTimeout(mask);
});
</script>
<template>
  <div class="grid min-w-0 gap-6">
    <section class="grid min-w-0 gap-3">
      <h3 class="font-semibold">1　保存连接信息</h3>
      <Field
        ><FieldLabel for="mcp-url">服务地址</FieldLabel>
        <div class="flex gap-2">
          <Input id="mcp-url" :model-value="address" readonly />
          <Button
            variant="outline"
            aria-label="复制服务地址"
            @click="copy(address)"
            ><Copy
          /></Button>
        </div>
      </Field>
      <Field v-if="token"
        ><FieldLabel for="mcp-token">访问令牌</FieldLabel>
        <div class="flex items-center gap-2">
          <Input
            id="mcp-token"
            :model-value="reveal ? token : '••••••••••••••••••••••••'"
            readonly
            autocomplete="off"
          />
          <IconButton
            :label="reveal ? '隐藏令牌' : '显示令牌 10 秒'"
            @click="toggle"
            ><EyeOff v-if="reveal" /><Eye v-else
          /></IconButton>
          <Button variant="outline" @click="copy(token, true)"
            ><Copy />复制令牌</Button
          >
        </div>
        <FieldDescription
          >令牌只在本页展示一次。请妥善保管，不要发到聊天、截图或提交到代码仓库。</FieldDescription
        ></Field
      >
      <FieldDescription v-else
        >已签发的令牌不会再次显示。遗失时请回到连接列表重置。</FieldDescription
      >
      <FieldDescription
        >到期时间　{{ dateText(connection.expiresAt) }}</FieldDescription
      >
    </section>
    <section class="grid gap-2">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h3 class="font-semibold">2　在 Codex 中添加 MCP 服务</h3>
        <Button variant="outline" @click="copy(config)"
          ><Copy />复制配置</Button
        >
      </div>
      <FieldDescription
        >将令牌保存到本机环境变量 YECHUAN_MCP_TOKEN，再将配置加入 Codex 的
        config.toml。配置不包含令牌。</FieldDescription
      >
    </section>
    <section class="grid gap-3">
      <h3 class="font-semibold">3　在 Codex 中发送测试指令</h3>
      <div class="flex flex-wrap items-center justify-between gap-3">
        <p class="text-sm">{{ instruction }}</p>
        <Button variant="outline" @click="copy(instruction)"
          ><Copy />复制指令</Button
        >
      </div>
      <div class="flex flex-wrap items-center gap-3">
        <span role="status" class="text-sm">{{
          status === "pending"
            ? "等待 Codex 验证…"
            : status === "active"
              ? "已收到客户端验证请求"
              : status === "timeout"
                ? "暂未收到 Codex 请求"
                : "授权已改变，请回到连接列表核对。"
        }}</span>
        <Button v-if="status === 'timeout'" variant="outline" @click="wait"
          >重新等待</Button
        >
        <Button
          v-if="status === 'pending' || status === 'timeout'"
          variant="outline"
          @click="help = !help"
          >检查配置</Button
        >
      </div>
      <FieldDescription v-if="help"
        >检查服务地址、环境变量名以及 Codex
        进程能否读取该变量。应用配置后重新打开 Codex
        并发送测试指令。只复制配置不会完成验证。</FieldDescription
      >
      <Alert v-if="status === 'active'">
        <AlertTitle
          >{{
            limited(data, connection)
              ? "身份验证通过，部分授权受限"
              : "连接验证通过"
          }}
          · {{ user.name }}</AlertTitle
        >
        <AlertDescription>
          <p>
            允许读取正文　{{
              connection.permissions.includes("read") ? "是" : "否"
            }}
            · {{ connection.scopes.length }} 个位置
          </p>
          <p>
            默认写入位置　{{
              connection.permissions.includes("create")
                ? locationName(locate(data, connection.destination))
                : "未授权创建草稿"
            }}
          </p>
          <p>
            发布权限　{{
              connection.permissions.includes("publish")
                ? "需要逐次确认"
                : "未开启"
            }}
          </p>
          <Button
            v-if="
              connection.permissions.includes('create') &&
              !limited(data, connection)
            "
            variant="outline"
            size="sm"
            @click="copy('请把刚才的排查过程整理成文章，保存到页川草稿。')"
            >复制首篇记录指令</Button
          >
        </AlertDescription>
      </Alert>
    </section>
  </div>
</template>
