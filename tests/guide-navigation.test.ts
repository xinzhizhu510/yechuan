import assert from "node:assert/strict";
import { test } from "node:test";
import { chapterNavigation } from "../apps/web/src/guideNavigation.ts";
import { render } from "../apps/web/src/workspace.ts";

const book = "0".repeat(32);
const chapters = ["返回手册", "安装与部署", "第一次使用", "文集与文档"].map(
  (title, index) => ({
    title,
    id: String(index + 1).repeat(32),
    parentId: "",
    kind: "doc" as const,
    position: index,
  }),
);
const [home, before, now, next] = chapters;
const href = (id: string) => "#book/" + book + "/" + id;
const root = "[返回手册](" + href(home.id) + ")";
const legacy = root + " · [下一篇 · 文集与文档](" + href(next.id) + ")";
const full = "[上一篇 · 安装与部署](" + href(before.id) + ") · " + legacy;
const context = { bookId: book, currentId: now.id, items: chapters };
const guest = {
  documents: new Set(chapters.map((c) => c.id)),
  allowDownload: false,
};

test("既有两项导航和带上一篇的手册，在同级目录中按当前位置解析三项", () => {
  for (const body of [legacy, full]) {
    const content = render("正文\n\n" + body + "\n");
    const nav = chapterNavigation(content.guide, {
      ...context,
      items: [...chapters].reverse(),
    });
    assert.equal(nav?.previous?.href, href(before.id));
    assert.equal(nav?.home.href, href(home.id));
    assert.equal(nav?.next?.href, href(next.id));
    assert.equal(content.blocks.at(-1)?.start, 3);
  }
});
test("首尾章节不回绕，不在普通段落、引用、代码、外链或跨文集链接中创建导航", () => {
  const first = chapterNavigation(render(root).guide, {
    ...context,
    currentId: before.id,
  });
  assert.equal(first?.previous, undefined);
  assert.equal(first?.next?.title, now.title);
  const last = chapterNavigation(render(root).guide, {
    ...context,
    currentId: next.id,
  });
  assert.equal(last?.previous?.title, now.title);
  assert.equal(last?.next, undefined);
  for (const body of [
    "正文 " + legacy,
    legacy + "\n\n结束",
    "> " + legacy,
    "- " + legacy,
    "~~~\n" + legacy + "\n~~~",
    legacy + "\n文字",
    "[返回手册](https://example.org)",
    legacy.replace(book, "e".repeat(32)),
    root + " · [下一篇 · 示例](https://example.org)",
  ]) {
    assert.equal(render(body).guide, undefined, body);
  }
  assert.equal(
    chapterNavigation(render(full).guide, {
      ...context,
      bookId: "a".repeat(32),
    }),
    undefined,
  );
  assert.equal(
    chapterNavigation(render(full).guide, {
      ...context,
      items: [
        home,
        { ...before, deleted: true },
        now,
        { ...next, parentId: home.id },
      ],
    })?.previous,
    undefined,
  );
});
test("访客导航只使用当次分享可读的文档、顺序和标题，不生成工作区地址", () => {
  const visible = [home, now, { ...before, title: "重新发布的章节" }];
  const content = render(full, {
    ...guest,
    documents: new Set(visible.map((c) => c.id)),
  });
  const nav = chapterNavigation(content.guide, {
    currentId: now.id,
    items: visible,
  });
  assert.equal(nav?.previous, undefined);
  assert.equal(nav?.next?.title, "重新发布的章节");
  assert.equal(nav?.next?.guestId, before.id);
  assert.equal(nav?.home.guestId, home.id);
  assert.equal(nav?.home.href, "#document");
  assert(!JSON.stringify(nav).includes("#book/"));
  assert(!JSON.stringify(nav).includes(next.id));
  const single = render(full, { ...guest, documents: new Set([now.id]) });
  assert.equal(single.guide, undefined);
  assert(!single.html.includes("#book/"));
  assert(!single.html.includes("data-guest-doc"));
});

const directory = { ...home, id: "5".repeat(32), title: "全部功能与流程目录" };
const guide = "[阅读指南](" + href(home.id) + ")";
const centers = guide + " · [全部功能](" + href(directory.id) + ")";
const prevLabel = "[上一篇](" + href(before.id) + ")";
const nextLabel = "[下一篇](" + href(next.id) + ")";
const chapter = [prevLabel, centers, nextLabel].join(" · ");
const nested = [before, now, next].map((item) => ({
  ...item,
  parentId: "a".repeat(32),
}));

test("双入口导航按当前子目录找前后篇，兼容无标题的首篇、末篇和调序", () => {
  const items = [directory, home, ...nested].reverse();
  const first = chapterNavigation(
    render("正文\n\n---\n\n" + centers + " · " + nextLabel).guide,
    { ...context, items, currentId: before.id },
  );
  assert.equal(first?.previous, undefined);
  assert.equal(first?.home.label, "阅读指南");
  assert.equal(first?.home.href, href(home.id));
  assert.equal(first?.directory?.href, href(directory.id));
  assert.equal(first?.next?.href, href(now.id));

  const last = chapterNavigation(render(prevLabel + " · " + centers).guide, {
    ...context,
    items,
    currentId: next.id,
  });
  assert.equal(last?.previous?.href, href(now.id));
  assert.equal(last?.next, undefined);

  const changed = chapterNavigation(render(chapter).guide, {
    ...context,
    items: [
      home,
      directory,
      { ...nested[2], title: "移到最前", position: 0 },
      nested[1],
      { ...nested[0], deleted: true },
      {
        ...home,
        kind: "folder",
        id: "6".repeat(32),
        parentId: nested[1].parentId,
      },
      { ...next, id: "7".repeat(32), parentId: "b".repeat(32) },
    ],
  });
  assert.equal(changed?.previous?.title, "移到最前");
  assert.equal(changed?.next, undefined);
});

test("索引文档只展示所写的中心入口，根层正文也不会把目录当成相邻章节", () => {
  const items = [home, directory, ...chapters.slice(1)];
  const current = { ...context, items };
  for (const body of [guide, centers]) {
    const nav = chapterNavigation(render(body).guide, current);
    assert.equal(nav?.home.href, href(home.id));
    assert.equal(
      nav?.directory?.title,
      body === centers ? directory.title : undefined,
    );
    assert.equal(nav?.previous, undefined);
    assert.equal(nav?.next, undefined);
  }
  const first = chapterNavigation(render(chapter).guide, {
    ...current,
    currentId: before.id,
  });
  assert.equal(first?.previous, undefined);
  assert.equal(first?.next?.href, href(now.id));
  for (const id of [home.id, directory.id, "e".repeat(32)])
    assert.equal(
      chapterNavigation(render(chapter).guide, { ...current, currentId: id }),
      undefined,
    );
});

test("链接顺序、目标与段落结构必须符合站内导航规范", () => {
  for (const body of [
    "更多 " + centers,
    centers + " 。",
    centers + "\n\n继续阅读",
    "> " + chapter,
    "- " + chapter,
    "~~~md\n" + chapter + "\n~~~",
    chapter.replace("阅读指南", "其他链接"),
    centers + " · " + guide,
    centers.replace(directory.id, home.id),
    centers.replace(href(directory.id), "https://example.org"),
    chapter.replace(book, "c".repeat(32)),
    centers.replace(
      href(directory.id),
      href(directory.id).replace(book, "c".repeat(32)),
    ),
    nextLabel + " · " + centers,
    chapter + " · " + nextLabel,
  ])
    assert.equal(render(body).guide, undefined, body);
});

test("分享只渲染可见的目录入口和同级页面，隐藏目标不会跟随导航元数据", () => {
  const items = [home, nested[1], nested[0]];
  const content = render(chapter, {
    ...guest,
    documents: new Set(items.map((i) => i.id)),
  });
  const nav = chapterNavigation(content.guide, { currentId: now.id, items });
  assert.equal(nav?.home.guestId, home.id);
  assert.equal(nav?.directory, undefined);
  assert.equal(nav?.previous, undefined);
  assert.equal(nav?.next?.guestId, before.id);
  const output = JSON.stringify([content.guide, content.html, nav]);
  for (const hidden of [next.id, directory.id, "#book/"])
    assert(!output.includes(hidden));
  const visible = [...items, directory];
  const restored = chapterNavigation(
    render(chapter, { ...guest, documents: new Set(visible.map((i) => i.id)) })
      .guide,
    { currentId: now.id, items: visible },
  );
  assert.equal(restored?.directory?.guestId, directory.id);
  assert.equal(restored?.directory?.href, "#document");
});
