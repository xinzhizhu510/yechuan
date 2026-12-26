import { computed, watch, type Ref } from "vue";
import type { User } from "@/api";
import { toast } from "@/lib/feedback";

const routes = { users: "#admin/users", storage: "#admin/storage" } as const;
type AdminPage = keyof typeof routes;

export function useAdminNavigation(
  hash: Ref<string>,
  user: Ref<User | null>,
  loading: Ref<boolean>,
) {
  const migration = computed(() =>
    /^#admin\/storage\/migrations(?:\/([a-f0-9]{32}))?$/.exec(hash.value),
  );
  const invalidTask = computed(
    () =>
      !migration.value &&
      hash.value.startsWith(routes.storage + "/migrations/"),
  );
  const target = computed(() =>
    migration.value || invalidTask.value
      ? "storage"
      : (Object.keys(routes) as AdminPage[]).find(
          (page) => routes[page] === hash.value,
        ),
  );
  const adminPage = computed(() =>
    user.value?.admin ? target.value : undefined,
  );
  // undefined 表示存储配置，空字符串表示任务列表，其余为当前任务 ID。
  const migrationId = computed(() =>
    user.value?.admin && migration.value
      ? (migration.value[1] ?? "")
      : undefined,
  );
  function home() {
    history.replaceState(null, "", "#");
    hash.value = "";
  }
  watch(
    [loading, user, target, invalidTask],
    () => {
      // 未登录时保留深链供登录后恢复，确认失权后移除入口和对应地址。
      if (!loading.value && user.value && !user.value.admin && target.value) {
        home();
        toast.error("当前账号没有系统管理权限。");
      } else if (!loading.value && user.value?.admin && invalidTask.value) {
        openMigration("", true);
        toast.error("迁移任务地址无效，已返回任务列表。");
      }
    },
    { immediate: true },
  );

  function openAdmin(page?: AdminPage, fromHub?: string) {
    if (!user.value?.admin) return;
    if (!page) {
      // 直达管理地址时没有上级工作台历史，关闭弹层也不能退出本站。
      if (history.state?.adminDepth && adminPage.value)
        history.go(-history.state.adminDepth);
      else home();
      return;
    }
    if (page === adminPage.value) return;
    const next = routes[page];
    // 只记录背景菜单，避免把邀请凭据复制到管理页的浏览器历史中。
    const adminHost = fromHub?.startsWith("#invite/") ? "#teams/join" : fromHub;
    history.pushState({ adminDepth: 1, adminHost }, "", next);
    hash.value = next;
  }
  function openMigration(id?: string, replace = false) {
    if (adminPage.value !== "storage") return;
    const next =
      routes.storage +
      (id === undefined ? "" : "/migrations" + (id ? "/" + id : ""));
    if (next === hash.value) return;
    const state = history.state;
    if (state?.parentAdmin === next) return history.back();
    // 直达详情没有父级记录。返回上级或切换到另一条任务时复用当前记录。
    if (replace || id === undefined || migrationId.value) {
      history.replaceState(state, "", next);
    } else {
      history.pushState(
        {
          parentAdmin: hash.value,
          adminHost: state?.adminHost,
          adminDepth: state?.adminDepth ? state.adminDepth + 1 : 0,
        },
        "",
        next,
      );
    }
    hash.value = next;
  }
  return { adminPage, migrationId, openAdmin, openMigration };
}
