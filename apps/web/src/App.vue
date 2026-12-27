<script setup lang="ts">
import StandaloneLayout from "@/components/StandaloneLayout.vue";
import {
  ref,
  nextTick,
  computed,
  reactive,
  provide,
  shallowRef,
  defineAsyncComponent,
  watchEffect,
  onMounted,
  onScopeDispose,
} from "vue";
import { useEventListener } from "@vueuse/core";
import { useMotionPreferences, vMotion } from "@/lib/motion";
import { defineAsyncPage } from "@/lib/asyncPage";
import { useRefresh } from "@/composables/useRefresh";
import { provideTheme } from "@/composables/useTheme";
import { provideWorkspacePreferences } from "@/composables/useWorkspacePreferences";
import { useAdminNavigation } from "@/composables/useAdminNavigation";
import { Toaster } from "@/components/ui/sonner";
import LoadError from "@/components/LoadError.vue";
import { Button } from "@/components/ui/button";
import { Empty, EmptyTitle } from "@/components/ui/empty";
import { toast } from "@/lib/feedback";
import PageSkeleton from "@/components/PageSkeleton.vue";
import { TooltipProvider } from "@/components/ui/tooltip";
import { clearSessions } from "@/spaces/memory";
import { spacesApi, type Space, type Directory } from "@/spaces/api";
import { preferred, sortedSpaces, scopeFor, parseInvite } from "@/spaces/model";
import {
  spaces,
  rememberSpace,
  recent,
  requestedSpace,
  spaceURL,
} from "@/spaces/context";
import { expectUser, message, type Session, type User } from "@/api";
import { bookApi, sessionApi } from "./team/api";
import AdminDialogs from "./team/AdminDialogs.vue";
import { useBookList, type BookListPosition } from "./team/useBookList";
import { clearDrafts } from "@/editor/drafts";
import type { Article } from "@/workspace";

import { openResults, openSearch } from "./search/navigation";
import {
  searchState,
  type Jump,
  type Hit,
  type Condition,
  type Match,
} from "./search/model";
import { historyKey } from "./search/useQueries";
useMotionPreferences();
const SearchPage = defineAsyncPage(() => import("./search/SearchPage.vue"));
const QuickSearch = defineAsyncComponent(
  () => import("./search/QuickSearch.vue"),
);
const Login = defineAsyncPage(() => import("./team/Login.vue"));
const GuestPage = defineAsyncPage(() => import("./share/guest/GuestPage.vue"));
const Books = defineAsyncPage(() => import("./team/Books.vue"));
const Library = defineAsyncPage(() => import("./library/Library.vue"));
const Demo = defineAsyncPage(() => import("./views/Workspace.vue"));

const LeaveDialog = defineAsyncComponent(
  () => import("@/spaces/LeaveDialog.vue"),
);
const leaveDialog = ref<{
  confirm: (preview: boolean) => Promise<boolean>;
  finish: () => void;
}>();
const SpaceHub = defineAsyncPage(() => import("@/spaces/SpaceHub.vue"));
const AccountCenter = defineAsyncPage(
  () => import("@/account/AccountCenter.vue"),
);
const user = shallowRef<User | null>(null);
const registration = ref<Session["registration"]>("open");
const currentSpace = shallowRef<Space>();
const directory = shallowRef<Directory>();
const visited = shallowRef<string[]>([]);
const scope = computed(() =>
  scopeFor(user.value?.id ?? "", currentSpace.value?.id ?? ""),
);
const locations = new Map<
  string,
  { path: string; position?: BookListPosition }
>();
const sorting = computed(() =>
  sortedSpaces(directory.value?.items ?? [], visited.value),
);
provide(spaces, {
  current: computed(() => currentSpace.value!),
  directory: computed(() => directory.value!),
  ordered: sorting,
  user: computed(() => user.value!),
  switchTo,
  refresh: recheck,
  logout: (invite = "") => action("logout", invite),
  updated,
});
const catalog = useBookList();
const { books, position, ready, pending, stale, error: listError } = catalog;
const docs = shallowRef<Article[]>([]);
const demoError = ref(""),
  demoLoading = ref(false);
let demoRequest: AbortController | undefined;
onScopeDispose(() => demoRequest?.abort());
const setup = ref(false),
  loading = ref(true),
  busy = ref(false),
  startError = ref("");
const hash = ref(location.hash);
const invite = computed(() =>
  hash.value.startsWith("#invite/") ? parseInvite(hash.value) : "",
);
const guest = computed(() => hash.value.startsWith("#share/"));
const account = () => (guest.value ? "guest" : (user.value?.id ?? "visitor"));
const { dark } = provideTheme(account);
provideWorkspacePreferences(account);
const { adminPage, migrationId, openAdmin, openMigration } = useAdminNavigation(
  hash,
  user,
  loading,
);
// 平台弹窗可从工作台和管理菜单打开，保留进入时的页面和侧栏位置。
const hub = computed(() => {
  const path = adminPage.value ? history.state?.adminHost : hash.value;
  return typeof path === "string" &&
    (/^#(?:account|teams|invite|space)(?:\/|$)/.test(path) ||
      [
        "#admin/spaces",
        "#admin/settings",
        "#admin/ai",
        "#admin/connectors",
      ].includes(path))
    ? path
    : "";
});
const route = computed(() =>
  /^#book\/([a-f0-9]{32})(?:\/([a-f0-9]{32}))?$/.exec(hash.value),
);
const book = computed(() =>
  books.value.find((b) => b.id === route.value?.[1] && !b.deleted),
);
watchEffect(() => {
  if (
    !loading.value &&
    !user.value &&
    !guest.value &&
    hash.value !== "#demo" &&
    !startError.value
  ) {
    document.title = setup.value ? "创建管理员账号 · 页川" : "登录 · 页川";
    return;
  }
  document.title = guest.value
    ? "分享阅读 · 页川"
    : migrationId.value !== undefined
      ? (migrationId.value ? "迁移详情" : "存量文件迁移") + " · 页川"
      : adminPage.value
        ? (adminPage.value === "users" ? "平台账号" : "文件存储") + " · 页川"
        : hub.value
          ? "空间与账号 · 页川"
          : hash.value === "#search"
            ? "全局搜索 · 页川"
            : book.value
              ? book.value.name + " · 页川"
              : user.value && hash.value !== "#demo"
                ? "文集工作台 · 页川"
                : "页川 · 团队文档";
});
const workspace = ref<{
  leave: () => Promise<boolean>;
  unsaved: () => boolean;
}>();
const search = reactive(searchState());
const quickOpened = ref(false),
  quickUsed = ref(false);
const jump = shallowRef<Jump>();
let serial = 0,
  previous = "";
function showSearch() {
  if (
    !user.value ||
    !ready.value ||
    loading.value ||
    hash.value === "#demo" ||
    guest.value
  )
    return;
  quickUsed.value = true;
  quickOpened.value = true;
}
provide(openSearch, showSearch);
provide(openResults, fullSearch);
useEventListener(window, "keydown", (e) => {
  if (
    !user.value ||
    guest.value ||
    hash.value === "#demo" ||
    e.defaultPrevented ||
    e.isComposing ||
    e.keyCode === 229 ||
    !(e.ctrlKey || e.metaKey) ||
    e.altKey ||
    document.querySelector('[role="dialog"],[role="alertdialog"]')
  )
    return;
  const key = e.key.toLowerCase();
  const editing = e.target instanceof Element && e.target.closest(".cm-editor");
  if ((key === "k" && !e.shiftKey && !editing) || (key === "f" && e.shiftKey)) {
    e.preventDefault();
    showSearch();
  }
});
function finishJump(id: number) {
  if (jump.value?.serial === id) jump.value = undefined;
}
function navigate(target: string) {
  if (hash.value !== target) history.pushState(null, "", target || "#");
  hash.value = target;
}
async function canLeave() {
  const current = user.value?.id;
  quickOpened.value = false;
  if (workspace.value?.leave && !(await workspace.value.leave())) return false;
  return !!current && current === user.value?.id;
}
async function fullSearch(condition: Condition) {
  if (!(await canLeave())) return;
  if (hash.value !== "#search") previous = hash.value;
  Object.assign(search, searchState(), condition);
  navigate("#search");
  history.replaceState({ fromSearch: previous }, "", "#search");
  void refresh();
}
async function visit(hit: Hit, match: Match) {
  const actor = user.value?.id;
  const from = hash.value;
  // 结果出现后角色可能已变化，跳转前更新工作区权限，过期请求不得覆盖新的导航。
  if (!(await refresh()) || actor !== user.value?.id || hash.value !== from)
    return;
  if (!books.value.some((b) => b.id === hit.bookId && !b.deleted)) {
    quickOpened.value = false;
    toast.error("该文集已移除或访问权限已变更。");
    return;
  }
  if (!(await canLeave()) || hash.value !== from) return;
  jump.value = {
    serial: ++serial,
    bookId: hit.bookId,
    nodeId: hit.nodeId,
    kind: hit.kind,
    version: match.version,
    line: match.line,
    source: match.source,
  };
  navigate(
    "#book/" + hit.bookId + (hit.kind === "doc" ? "/" + hit.nodeId : ""),
  );
}
function returnFromSearch() {
  if (
    history.length > 1 &&
    previous !== hash.value &&
    history.state?.fromSearch === previous
  )
    history.back();
  else location.hash = previous;
}
let sessionRequest: AbortController | undefined;
let sessionFailed = false;
function rememberList(id: string, state: BookListPosition) {
  if (user.value?.id === id && ready.value) position.value = state;
}
function resetWorkspace() {
  leaveDialog.value?.finish();
  catalog.reset();
  quickOpened.value = quickUsed.value = false;
  Object.assign(search, searchState());
  jump.value = undefined;
  previous = "";
}
function purge(id: string) {
  locations.delete(id);
  if (!user.value) return;
  const key = scopeFor(user.value.id, id);
  clearSessions(key);
  clearDrafts(key);
  try {
    sessionStorage.removeItem(historyKey(key));
    localStorage.removeItem("yechuan:search:saved:" + key);
  } catch {
    /* 隐私模式。 */
  }
}
let checking: AbortController | undefined;
onScopeDispose(() => checking?.abort());
function setAccount(u: User | null) {
  sessionRequest?.abort();
  sessionFailed = false;
  checking?.abort();
  resetWorkspace();
  locations.clear();
  clearSessions();
  if (user.value && user.value.id !== u?.id) {
    toast.clear();
    clearDrafts(user.value.id);
    try {
      for (const key of Object.keys(sessionStorage))
        if (key.startsWith(historyKey(user.value.id) + ":"))
          sessionStorage.removeItem(key);
    } catch {
      /* 浏览器可禁用会话存储。 */
    }
  }
  directory.value = undefined;
  currentSpace.value = undefined;
  user.value = u;
  expectUser(u?.id ?? "");
}
function expire() {
  setAccount(null);
  setup.value = false;
  loading.value = false;
  startError.value = "";
}
async function refresh() {
  if (!user.value || !currentSpace.value || guest.value) return;
  // 会话复核失败时先确认身份，不能只靠刷新列表解除操作限制。
  if (sessionFailed) return sync();
  const loaded = await catalog.load(scope.value);
  if (!loaded) {
    if (!ready.value) quickOpened.value = false;
    return loaded;
  }
  if (route.value && !book.value) {
    history.replaceState(null, "", "#");
    hash.value = "";
    toast.error("文集已移除或访问权限已变更。");
  }
  return true;
}
function updated(u: User) {
  if (user.value?.id !== u.id) return;
  if (user.value.mustChangePassword || u.mustChangePassword)
    return void authenticated(u);
  user.value = u;
  void recheck().catch((reason) => toast.error(message(reason)));
}
async function readSpaces() {
  checking?.abort();
  checking = new AbortController();
  const { signal } = checking;
  const next = await spacesApi.list(signal);
  signal.throwIfAborted();
  for (const old of directory.value?.items ?? []) {
    if (
      old.status === "active" &&
      !next.items.some((item) => item.id === old.id && item.status === "active")
    )
      purge(old.id);
  }
  directory.value = next;
  return next;
}
async function activate(space: Space, nextHash: string, push = false) {
  const actor = user.value;
  if (!actor) return;
  sessionFailed = false;
  resetWorkspace();
  currentSpace.value = space;
  visited.value = rememberSpace(actor.id, space.id);
  expectUser(actor.id, space.id);
  hash.value = nextHash;
  const url = spaceURL(space.id, nextHash);
  if (push) history.pushState(null, "", url);
  else history.replaceState(history.state, "", url);
  const saved = locations.get(space.id);
  const loaded = await refresh();
  if (loaded && actor === user.value && currentSpace.value?.id === space.id)
    position.value = saved?.position;
}
async function recheck() {
  if (
    !user.value ||
    !currentSpace.value ||
    user.value.mustChangePassword ||
    guest.value
  )
    return false;
  const id = currentSpace.value.id;
  const actor = user.value;
  const next = await readSpaces();
  if (actor !== user.value || currentSpace.value?.id !== id) return false;
  const target = preferred(next, id, "");
  if (target.id !== id) {
    loading.value = true;
    try {
      await activate(target, "");
      toast.error("该团队已不可用，已返回个人空间。");
    } finally {
      loading.value = false;
    }
    return false;
  }
  currentSpace.value = target;
  return true;
}
async function switchTo(id: string, target?: string, back = false) {
  const old = currentSpace.value,
    actor = user.value;
  if (!old || !actor || loading.value || busy.value) return;
  const origin = hash.value;
  const preview = !!document.querySelector('[data-space-preview="true"]');
  if (
    (preview || workspace.value?.unsaved?.()) &&
    !(await leaveDialog.value?.confirm(preview))
  ) {
    if (back) history.replaceState(null, "", spaceURL(old.id, origin));
    return;
  }
  if (!(await canLeave())) {
    if (back) history.replaceState(null, "", spaceURL(old.id, origin));
    toast.error("请先完成保存或处理当前冲突，再切换空间。");
    return;
  }
  if (actor !== user.value || old.id !== currentSpace.value?.id) return;
  sessionRequest?.abort();
  loading.value = true;
  startError.value = "";
  await nextTick();
  const saved = locations.get(old.id);
  locations.set(old.id, {
    path: origin.startsWith("#book/")
      ? origin
      : hub.value
        ? (saved?.path ?? "")
        : "",
    position: position.value ?? saved?.position,
  });
  try {
    const next = await readSpaces();
    const space = preferred(next, id, "");
    const denied = space.id !== id;
    const nextHash = denied ? "" : (target ?? locations.get(id)?.path ?? "");
    await activate(space, nextHash, !back);
    if (denied) toast.error("该团队已不可用，已返回个人空间。");
  } catch (reason) {
    if (actor === user.value) startError.value = message(reason);
  } finally {
    if (actor === user.value) loading.value = false;
  }
}
async function authenticated(u: User) {
  loading.value = true;
  startError.value = "";
  setup.value = false;
  setAccount(u);
  try {
    if (u.mustChangePassword) return;
    const next = await readSpaces();
    if (user.value !== u) return;
    const target = preferred(next, requestedSpace(), recent(u.id)[0] ?? "");
    const denied = !!requestedSpace() && requestedSpace() !== target.id;
    await activate(target, denied && !invite.value ? "" : hash.value);
    if (denied && !invite.value)
      toast.error("原空间已不可用，已返回个人空间。");
  } catch (reason) {
    if (user.value === u) startError.value = message(reason);
  } finally {
    if (user.value === u && !guest.value) loading.value = false;
  }
}
// 示例是独立的公开资源。读取失败时保留重试入口，不阻塞登录或文集加载。
async function loadDemo() {
  demoRequest?.abort();
  demoRequest = new AbortController();
  const { signal } = demoRequest;
  demoLoading.value = true;
  try {
    const items = await sessionApi.demo(signal);
    if (signal.aborted) return;
    docs.value = items ?? [];
    demoError.value = "";
  } catch (error) {
    if (signal.aborted) return;
    docs.value = [];
    demoError.value = message(error);
  } finally {
    if (!signal.aborted) demoLoading.value = false;
  }
}
async function start() {
  loading.value = true;
  startError.value = "";
  sessionRequest?.abort();
  sessionRequest = new AbortController();
  const { signal } = sessionRequest;
  try {
    void loadDemo();
    const session = await sessionApi.read(signal);
    if (signal.aborted) return;
    setup.value = session.setup;
    registration.value = session.registration;
    if (session.user) await authenticated(session.user);
    else setAccount(null);
  } catch (e) {
    if (!signal.aborted) startError.value = message(e);
  } finally {
    if (sessionRequest?.signal === signal) loading.value = false;
  }
}
async function open(id: string) {
  if (!books.value.some((b) => b.id === id)) await refresh();
  if (books.value.some((b) => b.id === id)) location.hash = "book/" + id;
}
async function action(kind: "logout" | "seed", keepInvitation = "") {
  if (
    busy.value ||
    !user.value ||
    (kind === "seed" && (!ready.value || stale.value))
  )
    return;
  if (kind === "logout" && !(await canLeave())) {
    toast.error("请先保存文档或处理冲突，再退出登录。");
    return;
  }
  const actor = user.value!.id;
  busy.value = true;
  try {
    if (kind === "logout") {
      await sessionApi.logout();
      if (actor !== user.value?.id) return;
      expire();
      hash.value = keepInvitation ? "#invite/" + keepInvitation : "";
      history.replaceState(null, "", spaceURL("", hash.value));
      await start();
    } else {
      const { id } = await bookApi.example();
      if (actor !== user.value?.id) return;
      toast.success("示例文集已导入");
      await open(id);
    }
  } catch (e) {
    if (actor === user.value?.id) toast.error(message(e));
  } finally {
    busy.value = false;
  }
}
async function sync(): Promise<boolean | undefined> {
  if (
    !user.value ||
    guest.value ||
    document.hidden ||
    loading.value ||
    busy.value ||
    pending.value
  )
    return;
  const current = user.value;
  sessionRequest?.abort();
  sessionRequest = new AbortController();
  const { signal } = sessionRequest;
  try {
    const session = await sessionApi.read(signal);
    if (signal.aborted || current !== user.value) return;
    if (session.user?.id !== current.id) {
      expire();
      registration.value = session.registration;
      toast.error("登录账号已变化，请重新登录。");
      return;
    }
    sessionFailed = false;
    registration.value = session.registration;
    if (current.mustChangePassword !== session.user.mustChangePassword) {
      await authenticated(session.user);
      return true;
    }
    user.value = session.user;
    if (!(await recheck())) return false;
    return await refresh();
  } catch (e) {
    if (
      current.id !== user.value?.id ||
      guest.value ||
      signal.aborted ||
      (e instanceof DOMException && e.name === "AbortError")
    )
      return;
    sessionFailed = true;
    catalog.cancel();
    catalog.failed(e);
    return false;
  }
}
useEventListener(window, "space-expired", () => {
  if (
    !user.value ||
    loading.value ||
    guest.value ||
    !currentSpace.value ||
    currentSpace.value.personal
  )
    return;
  purge(currentSpace.value.id);
  resetWorkspace();
  void recheck()
    .then((ok) => {
      if (ok) void refresh();
    })
    .catch((reason) => catalog.failed(reason));
});
useEventListener(window, "session-expired", () => {
  if (!user.value) return;
  expire();
  toast.error("登录已失效，请重新登录。");
  // 会话变化后不以另一个标签页的账号自动打开原文档。
  void sessionApi
    .read()
    .then((session) => {
      if (!user.value) registration.value = session.registration;
    })
    .catch(() => {});
});
useRefresh(sync, 30000);
useEventListener(window, "popstate", () => {
  const id = requestedSpace();
  if (
    id &&
    currentSpace.value &&
    id !== currentSpace.value.id &&
    !location.hash.startsWith("#share/")
  )
    void switchTo(id, location.hash, true);
});
useEventListener(window, "hashchange", async () => {
  if (
    currentSpace.value &&
    requestedSpace() &&
    !location.hash.startsWith("#share/") &&
    requestedSpace() !== currentSpace.value.id
  )
    return;
  const target = location.hash;
  const previousBook = book.value?.id;
  const allowed = !workspace.value?.leave || (await workspace.value.leave());
  // 保存期间若已发生下一次导航，旧的离开结果不能覆盖新地址。
  if (location.hash !== target) return;
  if (!allowed) {
    history.replaceState(null, "", hash.value);
    return;
  }
  jump.value = undefined;
  const leavingShare = guest.value;
  const fromStorage = adminPage.value === "storage";
  hash.value = target;
  if (guest.value) {
    sessionRequest?.abort();
    demoRequest?.abort();
    catalog.cancel();
    toast.clear();
    quickOpened.value = false;
    return;
  }
  if (leavingShare) return start();
  if (fromStorage && adminPage.value === "storage") return;
  // 管理页自取数据，同一文集内切文会按权限读取目标正文。
  // 进入其他文集、返回工作台或授权待复核时仍刷新文集列表。
  if (
    ready.value &&
    !stale.value &&
    !sessionFailed &&
    (hub.value || (previousBook && previousBook === route.value?.[1]))
  )
    return;
  if (user.value) await refresh();
});
function showDemo() {
  if (demoError.value) void loadDemo();
  location.hash = "demo";
}
function leaveDemo() {
  location.hash = "";
}
function remember(id: string, push = false) {
  if (!book.value) return;
  const next = "#book/" + book.value.id + (id ? "/" + id : "");
  if (next === hash.value) return;
  // 主动打开文档才加入导航历史，自动刷新和关闭标签只修正当前地址。
  if (push) return navigate(next);
  hash.value = next;
  history.replaceState(null, "", next);
}
onMounted(() => {
  if (!guest.value) void start();
});
</script>
<template>
  <TooltipProvider>
    <Toaster
      :theme="dark ? 'dark' : 'light'"
      position="top-center"
      container-aria-label="操作提示"
    />
    <GuestPage
      v-if="guest"
      :key="hash"
      :token="hash.slice(7)"
      @authenticated="setAccount"
    />
    <template v-else>
      <StandaloneLayout v-if="loading" as="main" class="place-items-center">
        <PageSkeleton label="正在打开页川…" />
      </StandaloneLayout>
      <StandaloneLayout v-else-if="startError" v-motion:page as="main">
        <LoadError :error="startError" @retry="start" />
      </StandaloneLayout>
      <Demo v-else-if="hash === '#demo' && docs.length" :docs="docs" />
      <StandaloneLayout
        v-else-if="hash === '#demo'"
        as="main"
        class="gap-3 p-4"
      >
        <LoadError
          v-if="demoError"
          :error="demoError"
          :loading="demoLoading"
          @retry="loadDemo"
        />
        <PageSkeleton v-else-if="demoLoading" label="正在加载示例文集…" />
        <Empty v-else><EmptyTitle>暂无示例文集</EmptyTitle></Empty>
        <Button variant="outline" @click="leaveDemo">{{
          user ? "返回工作台" : "返回登录"
        }}</Button>
      </StandaloneLayout>
      <Login
        v-else-if="!user"
        :setup="setup"
        :registration="registration"
        :invite-code="invite"
        @invite="
          (code: string) => {
            if (parseInvite(code)) navigate('#invite/' + parseInvite(code));
          }
        "
        :demo-available="!!docs.length || !!demoError"
        :demo-error="demoError"
        @authenticated="authenticated"
        @reload-session="start"
        @demo="showDemo"
      />
      <AccountCenter
        v-else-if="user.mustChangePassword"
        :user="user"
        @changed="updated"
        @logout="action('logout')"
      />
      <SpaceHub
        v-else-if="hub && currentSpace"
        :key="scope + currentSpace.role + user.admin"
        :route="hub"
        :invite="invite"
        :admin-page="adminPage"
        @admin-page="openAdmin($event, hub)"
      />
      <SearchPage
        v-else-if="ready && hash === '#search'"
        :key="scope"
        :user="user"
        :books="books"
        :state="search"
        :stale="stale"
        @refresh="refresh"
        @state="Object.assign(search, $event)"
        @visit="visit"
        @back="returnFromSearch"
        @quick="showSearch"
      />
      <Library
        v-else-if="book"
        ref="workspace"
        :key="scope + book.id + book.role + book.archived"
        :book="book"
        :catalog-stale="stale"
        :catalog-loading="pending"
        :user="user"
        :initial="route?.[2]"
        :jump="jump?.bookId === book.id ? jump : undefined"
        @jumped="finishJump"
        @remember="remember"
        @refresh="refresh"
      />
      <Books
        v-else
        :key="scope"
        :admin-page="adminPage"
        @admin-page="openAdmin"
        :user="user"
        :books="books"
        :busy="busy"
        :pending="pending"
        :load-error="ready ? '' : listError"
        :stale="stale"
        :position="position"
        :demo-available="!!docs.length"
        :demo-error="demoError"
        :demo-loading="demoLoading"
        @retry-demo="loadDemo"
        @remember="rememberList"
        @logout="action('logout')"
        @open="open"
        @seed="action('seed')"
        @refresh="refresh"
      />
      <AdminDialogs
        v-if="
          user?.admin &&
          currentSpace &&
          !user.mustChangePassword &&
          !loading &&
          !startError &&
          !book &&
          hash !== '#demo' &&
          hash !== '#search'
        "
        :key="'admin-' + scope"
        :user="user"
        :admin-page="adminPage"
        :migration-id="migrationId"
        @admin-page="openAdmin()"
        @migration="openMigration"
        @recheck="sync"
      />
      <LeaveDialog v-if="user && currentSpace" ref="leaveDialog" />
      <QuickSearch
        v-if="user && ready && quickUsed"
        :key="'quick' + scope"
        v-model:open="quickOpened"
        :user-id="scope"
        :books="books"
        :stale="stale"
        @refresh="refresh"
        @full="fullSearch"
        @visit="visit"
      />
    </template>
  </TooltipProvider>
</template>
