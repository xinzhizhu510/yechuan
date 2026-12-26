import { test } from "node:test";
import assert from "node:assert/strict";
import { effectScope, nextTick, ref } from "vue";
import {
  useServerPagination,
  type Page,
} from "../apps/web/src/composables/useServerPagination.ts";

const result = (item: string, page = 1, total = 1): Page<string> => ({
  items: item ? [item] : [],
  page,
  total,
  pageSize: 20,
});

test("分页取消过期请求，晚到结果不会覆盖当前搜索，关闭后清空列表", async (t) => {
  const path = ref("/members");
  const scope = effectScope();
  t.after(() => scope.stop());
  const pending: {
    path: string;
    signal: AbortSignal;
    resolve: (page: Page<string>) => void;
  }[] = [];
  const list = scope.run(() =>
    useServerPagination<string>(
      () => path.value,
      (path, signal) =>
        new Promise((resolve) => pending.push({ path, signal, resolve })),
      assert.fail,
    ),
  )!;
  list.keyword.value = " 林&溪 ";
  const current = list.search();
  assert.ok(pending[0].signal.aborted);
  assert.equal(
    new URL(pending[1].path, "https://example.test").searchParams.get(
      "keyword",
    ),
    "林&溪",
  );
  pending[1].resolve(result("林&溪"));
  await current;
  pending[0].resolve(result("旧成员"));
  await nextTick();
  assert.deepEqual(list.rows.value, ["林&溪"]);
  assert.equal(list.loading.value, false);
  const refreshing = list.load();
  path.value = "";
  await nextTick();
  assert.ok(pending[2].signal.aborted);
  pending[2].resolve(result("已关闭"));
  await refreshing;
  assert.deepEqual(list.rows.value, []);
  assert.equal(list.keyword.value, "");
  assert.equal(list.total.value, 0);
  assert.equal(list.loading.value, false);
});
test("列表仅在同一查询刷新失败时保留数据，失权立即清空", async (t) => {
  const scope = effectScope();
  t.after(() => scope.stop());
  let status = 0;
  const messages: string[] = [];
  const list = scope.run(() =>
    useServerPagination<string>(
      () => "/users",
      async () => {
        if (status) throw { status };
        return result("叶子");
      },
      (msg) => messages.push(msg),
    ),
  )!;
  await nextTick();
  status = 503;
  await list.load();
  assert.ok(list.refreshError.value && list.unavailable.value);
  await list.load();
  assert.ok(list.refreshError.value && list.unavailable.value);
  assert.equal(messages.length, 1);
  assert.deepEqual(list.rows.value, ["叶子"]);
  status = 403;
  await list.load();
  assert.deepEqual(list.rows.value, []);
  assert.match(list.error.value, /权限/);
  assert.ok(list.unavailable.value);
  status = 0;
  await list.load();
  assert.equal(list.unavailable.value, false);
  status = 503;
  list.keyword.value = "别的账号";
  await list.search();
  assert.deepEqual(list.rows.value, []);
  assert.ok(list.error.value);
  assert.equal(messages.length, 1);
});
test("删除末页最后一行后仅回退一次，修改条数并重置查询从首页开始", async (t) => {
  const scope = effectScope();
  t.after(() => scope.stop());
  const calls: string[] = [];
  let count = 41;
  const list = scope.run(() =>
    useServerPagination<string>(
      () => "/users",
      async (url) => {
        calls.push(url);
        const params = new URLSearchParams(url.split("?")[1]);
        const page = Number(params.get("page")),
          pageSize = Number(params.get("pageSize"));
        return { ...result(String(page), page, count), pageSize };
      },
      assert.fail,
    ),
  )!;
  await nextTick();
  await list.changePage(3);
  count = 40;
  await list.load();
  assert.deepEqual(calls.slice(2), [
    "/users?page=3&pageSize=20",
    "/users?page=2&pageSize=20",
  ]);
  assert.equal(list.page.value, 2);
  assert.equal(list.pageCount.value, 2);
  await list.changePageSize(10);
  assert.equal(list.page.value, 1);
  assert.equal(list.pageCount.value, 4);
  await list.changePage(5);
  assert.equal(calls.length, 5);
  list.keyword.value = "林溪";
  await list.search();
  await list.reset();
  assert.equal(calls.at(-1), "/users?page=1&pageSize=10");
});
