import { test } from "node:test";
import assert from "node:assert/strict";
import {
  badge,
  choices,
  covers,
  invalidRules,
  locationName,
  route,
  target,
} from "../apps/web/src/connectors/routing.ts";
import type {
  Location,
  Connection,
  Overview,
} from "../apps/web/src/connectors/types.ts";

function setup() {
  const main: Location = {
    spaceId: "mine",
    bookId: "book",
    parentId: "",
    spaceName: "个人空间",
    bookName: "技术笔记",
    path: "",
    role: "editor",
    archived: false,
    permissions: ["search", "read", "create"],
    ancestors: [],
  };
  const team: Location = {
    ...main,
    spaceId: "other",
    spaceName: "团队",
    bookId: "other-book",
    parentId: "folder",
    path: "数据库",
  };
  const child: Location = {
    ...team,
    parentId: "child",
    path: "数据库 / 排查",
    ancestors: ["folder"],
  };
  const c: Connection = {
    id: "id",
    client: "codex",
    name: "设备",
    status: "active",
    version: 1,
    expiresAt: "",
    lastUsedAt: "",
    smart: true,
    templateId: "issue",
    scopes: [target(main), target(team)],
    permissions: ["read", "create"],
    destination: target(main),
    rules: [
      { project: "yechuan", target: target(child), templateId: "deploy" },
    ],
  };
  const data: Overview = {
    locations: [main, team, child],
    templates: ["issue", "deploy"].map((id) => ({
      id,
      name: id,
      description: "",
      body: "",
    })),
    connections: [c],
    policy: {
      enabled: true,
      openApi: false,
      personal: true,
      teams: true,
      maxConnections: 10,
      maxDays: 90,
      rate: 60,
      writeRate: 10,
      retentionDays: 90,
      version: 1,
      permissions: main.permissions,
      users: [],
      books: [],
    },
  };
  return { data, c, main, team, child };
}
test("文集根目录与下级目录按空间、文集及祖先 ID 判断授权", () => {
  const { main, team, child } = setup();
  assert.equal(locationName(main), "个人空间 / 技术笔记");
  assert.deepEqual(target(main), {
    spaceId: "mine",
    bookId: "book",
    parentId: "",
  });
  assert.ok(covers(team, child));
  assert.ok(covers({ ...team, parentId: "" }, child));
  assert.equal(covers(main, child), false);
  assert.equal(covers(team, { ...child, spaceId: "mine" }), false);
  assert.equal(covers(team, { ...child, bookId: "moved" }), false);
  assert.equal(covers(team, { ...child, ancestors: [] }), false);
});
test("项目优先匹配，授权被收回时不能退回个人空间", () => {
  const { data, c, child, main } = setup();
  assert.equal(route(data, c, "  YeCHUAn ").location, child);
  assert.equal(route(data, c, "yechuan").template?.id, "deploy");
  assert.equal(route(data, c, "unknown").location, main);
  assert.equal(invalidRules(data, c), "");
  c.scopes = [target(main)];
  assert.equal(route(data, c, "yechuan").location, undefined);
  assert.match(invalidRules(data, c), /yechuan/);
  assert.equal(badge(data, c).text, "部分受限");
});
test("归档、只读、无权写入的位置均不可作为新文章目标", () => {
  const { data, c, team, child, main } = setup();
  team.archived = true;
  child.permissions = ["read"];
  assert.deepEqual(choices(data, c), [main]);
  c.permissions = ["read"];
  assert.deepEqual(choices(data, c), []);
  assert.equal(route(data, c, "").location, undefined);
  c.status = "paused";
  assert.equal(badge(data, c).text, "已停用");
});
test("不同大小写的同一项目不能重复绑定", () => {
  const { data, c } = setup();
  c.rules.push({ ...c.rules[0], project: "Yechuan " });
  assert.match(invalidRules(data, c), /不重复/);
});
test("明确指定文集根目录优先于项目和智能分类，仍采用项目模板", () => {
  const { data, c, main } = setup();
  const result = route(data, c, "Yechuan", {
    explicit: target(main),
    title: "迁移检查清单",
  });
  assert.equal(result.source, "使用指定位置");
  assert.equal(result.location, main);
  assert.equal(result.template?.id, "deploy");
  assert.equal(result.needsClassification, false);
});
test("明确指定的目录失去写权限时不改投项目映射或默认文集", () => {
  const { data, c, team, child } = setup();
  team.permissions = ["read"];
  const explicit = target(team);
  assert.equal(route(data, c, "yechuan").location, child);
  for (const project of ["yechuan", ""]) {
    const result = route(data, c, project, { explicit, title: "日常排查" });
    assert.equal(result.source, "指定位置已失效");
    assert.equal(result.location, undefined);
    assert.equal(result.needsClassification, false);
  }
});
test("有标题时只提示需助手判断主题，项目优先且失效后不降级", () => {
  const { data, c, child, main } = setup();
  const options = { title: "数据库 / 排查" };
  const preview = route(data, c, "", options);
  assert.equal(preview.location, main);
  assert.equal(preview.needsClassification, true);
  assert.equal(route(data, c, "other", { title: "  " }).source, "使用默认位置");
  assert.equal(route(data, c, "yechuan", options).source, "命中项目映射");
  child.archived = true;
  assert.equal(route(data, c, "yechuan", options).source, "项目映射已失效");
  assert.equal(route(data, c, "yechuan", options).location, undefined);
  c.smart = false;
  assert.equal(route(data, c, "", options).source, "使用默认位置");
  main.archived = true;
  assert.equal(route(data, c, "", options).source, "默认位置已失效");
});
