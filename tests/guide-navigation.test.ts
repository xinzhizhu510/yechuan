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
