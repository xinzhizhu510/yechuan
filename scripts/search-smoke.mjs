import assert from "node:assert/strict";

const term = "栖鹭演练";
const search = (request, q, filters = {}, status = 200) =>
  request(
    "/search?" + new URLSearchParams({ q, ...filters }),
    undefined,
    status,
  );

async function empty(request, q, filters) {
  const result = await search(request, q, filters);
  assert.equal(result.total, 0, q);
  assert.deepEqual(result.items, [], q);
}

async function only(request, q, filters) {
  const result = await search(request, q, filters);
  assert.equal(result.total, 1, q);
  assert.equal(result.items.length, 1, q);
  return result.items[0];
}

// 使用登录流程签发的会话和独立文集，确保跨文集查询、总数与摘要遵循相同授权。
export async function testSearch(
  { owner, editor, reader, outsider },
  anonymous,
) {
  await search(anonymous, term, {}, 401);
  await owner("/search", undefined, 400);
  for (const q of ["   ", "字".repeat(129), '"未闭合', "-仅排除"])
    await search(owner, q, {}, 400);
  for (const filters of [
    { page: 0 },
    { pageSize: 51 },
    { bookId: "bad" },
    { scope: "invalid" },
    { source: "invalid" },
    { kind: "invalid" },
    { mode: "invalid" },
  ])
    await search(owner, term, filters, 400);

  const bookName = "鹭岛检索文集";
  const { id: bookId } = await owner("/books", {
    name: bookName,
    visibility: "members",
    description: "鹭岛资料简介",
    review: false,
  });
  const book = "/books/" + bookId;
  const root = book + "/nodes";
  const scoped = { bookId };
  let version = 1;
  async function grant(request, role) {
    const { user } = await request("/session");
    await owner(book + "/members", { name: user.name, role, version });
    version++;
  }
  await grant(editor, "editor");
  await grant(reader, "reader");
  const folderTitle = "海岸观测目录";
  const hiddenTitle = "保密亲鸟档案";
  const { id: folder } = await editor(root, {
    kind: "folder",
    title: folderTitle,
  });
  const { id: parent } = await editor(root, {
    kind: "doc",
    parentId: folder,
    title: hiddenTitle,
    body: "非公开父级",
  });
  const title = "公开观测记录";
  const { id } = await editor(root, {
    kind: "doc",
    parentId: parent,
    title,
    body:
      "# 夏季观察\n" +
      term +
      " 蓝翼 C++ Bird Watch 50%_A\n" +
      "后文".repeat(1024),
  });
  const path = root + "/" + id;
  await empty(reader, term);
  await editor(path, { action: "publish", version: 1 });
  const draftTitle = "尚未公开的观测修订";
  await editor(path, {
    action: "save",
    version: 1,
    title: draftTitle,
    body: "# 秋季观察\n补充记录\n" + term + " 红翼",
  });

  const published = await only(reader, term);
  assert.equal(published.nodeId, id);
  assert.equal(published.title, title);
  assert.equal(published.bookName, bookName);
  assert.deepEqual(published.path, [folderTitle]);
  assert.doesNotMatch(
    JSON.stringify(published),
    /保密亲鸟档案|修订|红翼|秋季观察/,
  );
  assert.equal(published.matches.length, 1);
  const [match] = published.matches;
  assert.equal(match.source, "published");
  assert.equal(match.title, title);
  assert.equal(match.version, 1);
  assert.equal(match.field, "body");
  assert.equal(match.mode, "exact");
  assert.deepEqual(match.highlights, [term]);
  assert.equal(match.line, 2);
  assert.ok(match.snippet.includes(term));
  assert.ok(!JSON.stringify(published).includes("后文".repeat(1024)));
  await empty(reader, hiddenTitle);
  await empty(reader, draftTitle);
  await empty(reader, term, { source: "draft" });
  await empty(outsider, term, scoped);
  await empty(outsider, bookName);

  // 拼音和模糊检索复用相同的授权快照。摘要、高亮和位置都必须指向原文。
  const smart = { ...scoped, mode: "smart" };
  for (const [q, mode, expected] of [
    ["qiluyanlian", "pinyin", term],
    ["qlyl", "pinyin", term],
    ["栖鹭演炼", "fuzzy", term],
    ["Brid", "fuzzy", "Bird"],
  ]) {
    const hit = await only(reader, q, { ...smart, scope: "body" });
    assert.equal(hit.nodeId, id);
    assert.equal(hit.matches.length, 1);
    const [found] = hit.matches;
    assert.equal(found.mode, mode);
    assert.equal(found.source, "published");
    assert.equal(found.line, 2);
    assert.deepEqual(found.highlights, [expected]);
    assert.ok(found.snippet.includes(expected));
    assert.doesNotMatch(JSON.stringify(hit), /保密亲鸟档案|修订|红翼|秋季观察/);
    await empty(reader, q, { ...scoped, mode: "exact" });
    await empty(reader, '"' + q + '"', smart);
    await empty(outsider, q, smart);
  }
  const typed = await only(editor, "qlyl -红翼", {
    ...scoped,
    mode: "pinyin",
    scope: "body",
  });
  assert.deepEqual(
    typed.matches.map((m) => m.source),
    ["published"],
  );
  const both = await only(editor, "栖鹭演炼", {
    ...scoped,
    mode: "fuzzy",
    scope: "body",
  });
  assert.deepEqual(
    both.matches.map((m) => m.source),
    ["draft", "published"],
  );
  await empty(reader, "bmqnda", smart);
  await empty(reader, "qiuji guancha", { ...smart, scope: "body" });
  await empty(reader, "qlyl", { ...smart, source: "draft" });
  for (const [q, kind, scope, expected] of [
    ["gkgcjl", "doc", "title", title],
    ["hagcml", "doc", "path", folderTitle],
    ["hagcml", "folder", "quick", folderTitle],
    ["ldjswj", "book", "title", bookName],
  ]) {
    const hit = await only(reader, q, { ...smart, kind, scope });
    assert.equal(hit.matches[0].mode, "pinyin");
    assert.deepEqual(hit.matches[0].highlights, [expected]);
  }

  const merged = await only(editor, term);
  assert.deepEqual(merged.path, [folderTitle, hiddenTitle]);
  assert.deepEqual(
    merged.matches.map((m) => [m.source, m.version, m.line]),
    [
      ["draft", 2, 3],
      ["published", 1, 2],
    ],
  );
  const draft = await only(editor, term, { source: "draft" });
  assert.deepEqual(draft.matches, [merged.matches[0]]);
  const live = await only(editor, term, { source: "published" });
  assert.deepEqual(live.matches, [match]);
  // 两个词分别命中线上与草稿时，不能拼成一个跨版本的 AND 结果。
  await empty(editor, "蓝翼 红翼", scoped);
  const byTitle = await only(editor, title, { scope: "title", kind: "doc" });
  assert.equal(byTitle.matches[0].field, "title");
  assert.equal(byTitle.matches[0].line, 0);
  assert.equal(byTitle.matches[0].source, "published");
  await empty(editor, term, { ...scoped, scope: "title" });
  const byPath = await only(editor, hiddenTitle, {
    scope: "path",
    kind: "doc",
  });
  assert.equal(byPath.nodeId, id);
  assert.equal(byPath.matches[0].field, "path");
  assert.equal(
    (await only(reader, folderTitle, { kind: "folder" })).nodeId,
    folder,
  );
  const byBook = await only(reader, "鹭岛资料简介", { kind: "book" });
  assert.equal(byBook.bookId, bookId);
  assert.equal(byBook.nodeId, "");
  assert.equal(byBook.matches[0].source, "book");

  const { id: second } = await editor(root, {
    kind: "doc",
    title: "候鸟观测补录",
    body: term + " 迁徙 C++ Bird Night Watch 50XA",
  });
  const otherPath = root + "/" + second;
  await editor(otherPath, { action: "publish", version: 1 });
  const { id: privateId } = await owner("/books", {
    name: "鹭岛私人札记",
    visibility: "private",
  });
  await owner("/books/" + privateId + "/nodes", {
    kind: "doc",
    title: "私人草稿",
    body: term,
  });
  assert.equal((await search(owner, term)).total, 3);
  assert.equal((await search(owner, term, scoped)).total, 2);
  await empty(editor, term, { bookId: privateId });
  await empty(outsider, term);
  for (const q of ['"bird watch"', "50%_A", "C++ -迁徙"])
    assert.equal(
      (await only(reader, q, { ...scoped, scope: "body" })).nodeId,
      id,
    );
  const page = (page) => search(editor, term, { page, pageSize: 1 });
  const first = await page(1);
  const next = await page(2);
  const past = await page(3);
  assert.equal(first.pageSize, 1);
  assert.equal(next.page, 2);
  for (const result of [first, next, past]) assert.equal(result.total, 2);
  assert.deepEqual(
    [...first.items, ...next.items].map((hit) => hit.nodeId).sort(),
    [id, second].sort(),
  );
  assert.deepEqual(past.items, []);
  assert.deepEqual(await page(1), first);

  // 原会话继续查询，撤下、回收、撤权后总数和命中必须立即同步。
  await owner(path, { action: "withdraw", version: 2 });
  assert.equal((await only(reader, term)).nodeId, second);
  await empty(reader, "gkgcjl", { ...smart, scope: "title" });
  assert.equal((await only(reader, "qlyl", smart)).nodeId, second);
  await empty(editor, "蓝翼", scoped);
  await owner(path, { action: "delete", version: 2 });
  assert.equal((await only(editor, term)).nodeId, second);
  await empty(owner, "红翼", scoped);
  await grant(reader, "remove");
  await empty(reader, term);
  await empty(reader, term, scoped);
  await empty(reader, "qlyl", smart);
  await empty(reader, "栖鹭演炼", smart);
  await owner(book, { action: "delete", version });
  await empty(owner, term, scoped);
  await empty(editor, term);
  console.log(
    "跨文集搜索、拼音与模糊匹配、原文高亮、版本合并、可见路径、查询语法、分页、撤下与撤权验证通过。",
  );
}
