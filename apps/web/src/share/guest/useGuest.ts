import { onMounted, onScopeDispose, ref, shallowRef } from "vue";
import { ApiError, message, transientFailure } from "@/api";
import { useRefresh } from "@/composables/useRefresh";
import { toast } from "@/lib/feedback";
import { guestApi } from "./api";
import { outline, type SharedTree, type SharedDocument } from "./model";

export function useGuest(token: string) {
  const tree = shallowRef<SharedTree>(),
    doc = shallowRef<SharedDocument>();
  const loading = ref(false),
    articleError = ref(""),
    busy = ref(false),
    problem = ref(""),
    selected = ref("");
  const gate = ref<"password" | "login" | "denied" | "closed" | "retry">(
    "retry",
  );
  let grant = "",
    expires: ReturnType<typeof setTimeout> | undefined;
  let session: AbortController | undefined,
    article: AbortController | undefined;
  function stop() {
    session?.abort();
    article?.abort();
    clearTimeout(expires);
  }
  function fail(e: unknown, recheckBook = false) {
    stop();
    tree.value = doc.value = undefined;
    articleError.value = "";
    busy.value = loading.value = false;
    problem.value = message(e);
    gate.value = "retry";
    if (recheckBook) {
      // 整本分享中的单篇下线与整条链接失效都返回 404。先撤下内容，再用原凭据复核剩余目录。
      selected.value = "";
      problem.value = "当前文档已不可用，请重新加载分享目录。";
      return;
    }
    // 权限复核失败时先隐藏旧内容。可重试故障保留访问凭据，重试不重复消耗访问次数。
    if (transientFailure(e)) {
      if (grant && e instanceof ApiError && !e.status)
        problem.value = "分享权限复核中断，请检查网络并重新加载。";
      return;
    }
    grant = "";
    selected.value = "";
    if (!(e instanceof ApiError)) return;
    if (e.code === "password_required" || e.code === "password_invalid") {
      gate.value = "password";
      if (e.code === "password_required") problem.value = "";
    } else if (e.status === 401) gate.value = "login";
    else if (e.status === 403) gate.value = "denied";
    else gate.value = "closed";
  }
  async function select(id: string) {
    const target = tree.value?.items.find(
      (i) => i.id === id && i.kind === "doc",
    );
    if (!target) return;
    article?.abort();
    article = new AbortController();
    const { signal } = article;
    articleError.value = "";
    doc.value = undefined;
    selected.value = id;
    loading.value = true;
    try {
      const item = await guestApi.read(grant, id, target.version, signal);
      if (signal.aborted) return;
      // 目录与正文分开读取，发布切换时只能展示本次目录授权的版本。
      if (item.id !== id || item.version !== target.version) {
        articleError.value = "文档版本已变化，请重新加载分享目录。";
        return;
      }
      doc.value = item;
    } catch (e) {
      if (signal.aborted) return;
      // 发布版切换只使本次目录快照失效。重试时复核目录，不能重开链接扣减访问次数。
      if (e instanceof ApiError && e.code === "share_changed") {
        articleError.value = message(e);
        return;
      }
      // 文章读取中断时保留已授权目录和原有到期计时。重试复用凭据，不重复打开分享。
      if (transientFailure(e))
        articleError.value =
          e instanceof ApiError && !e.status
            ? "文档读取中断，请检查网络并重新加载。"
            : message(e);
      else
        fail(
          e,
          e instanceof ApiError &&
            e.status === 404 &&
            tree.value?.single === false,
        );
    } finally {
      if (!signal.aborted) loading.value = false;
    }
  }
  // 访问凭据只保留在当前页面内存。后台复核、目录跳转与下载均不重新打开链接。
  async function connect(password = "", retryArticle = false) {
    if (busy.value) return;
    if (!/^[0-9a-f]{64}$/.test(token)) {
      fail(new ApiError(404, "share_unavailable", "分享链接无效"));
      return;
    }
    busy.value = true;
    problem.value = "";
    session?.abort();
    session = new AbortController();
    const { signal } = session;
    try {
      const data = grant
        ? await guestApi.status(grant, signal)
        : await guestApi.open(token, password, signal);
      if (signal.aborted) return;
      const previous = tree.value?.items.find(
        (item) => item.id === selected.value,
      );
      grant = data.accessToken;
      tree.value = data;
      clearTimeout(expires);
      expires = setTimeout(
        () =>
          fail(
            new ApiError(
              404,
              "share_expired",
              "本次阅读已到期，请重新打开分享链接。",
            ),
          ),
        Math.max(0, Date.parse(data.expiresAt) - Date.now()),
      );
      const target =
        data.items.find((i) => i.id === selected.value && i.kind === "doc") ??
        outline(data.items).find((row) => row.item.kind === "doc")?.item;
      if (!target) {
        fail(new ApiError(404, "no_content", "当前没有可阅读的文档。"));
        return;
      }
      // 后台复核期间访客仍可切换文章。目标消失或版本变化时，取消旧请求再读取。
      const changed =
        previous?.id !== target.id || previous.version !== target.version;
      if (
        changed ||
        (!loading.value &&
          (retryArticle || !articleError.value) &&
          (doc.value?.id !== target.id || doc.value.version !== target.version))
      )
        await select(target.id);
    } catch (e) {
      if (signal.aborted) return;
      // 访问密码提交遇到限流或网络中断时保留输入。首次打开和权限复核失败仍走读取恢复流程。
      if (password && !grant && transientFailure(e)) toast.error(message(e));
      else fail(e);
    } finally {
      if (!signal.aborted) busy.value = false;
    }
  }
  useRefresh(async () => {
    if (tree.value && !loading.value && !busy.value) await connect();
  }, 10000);
  onMounted(() => connect());
  onScopeDispose(stop);
  return {
    tree,
    doc,
    loading,
    busy,
    problem,
    articleError,
    gate,
    selected,
    select,
    connect,
    fail,
  };
}
