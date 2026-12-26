import { EditorState } from "@codemirror/state";
import { markdown } from "@codemirror/lang-markdown";
import { format } from "../apps/web/src/editor/commands.ts";
import { languageChange } from "../apps/web/src/editor/codeTarget.ts";
import { test } from "node:test";
import assert from "node:assert/strict";
import { render } from "../apps/web/src/workspace.ts";
import {
  codeLanguageLabel,
  codeLanguages,
  highlightCode,
  maxHighlightLength,
} from "../apps/web/src/lib/codeHighlight.ts";

test("常用语言、别名和带附加信息的围栏使用同一高亮规则，复制内容保留原文", () => {
  const samples = {
    Go: "func main() {}",
    js: 'const title = "菜单";',
    TSX: "const el: JSX.Element = <main />;",
    py: "def main(): pass",
    Java: "class Main {}",
    kt: "fun main() {}",
    "C#": "class User {}",
    "c++": "int main() { return 0; }",
    rs: "fn main() {}",
    swift: "let number = 3",
    dart: "void main() {}",
    json: '{"number": 3}',
    yml: "name: example",
    toml: 'name = "demo"',
    docker: "FROM alpine",
    nginx: "location / {}",
    ps1: 'Write-Host "测试"',
    shell: 'echo "hello"',
    mysql: "SELECT * FROM items",
    gql: "query { name }",
    md: "## 标题",
  };
  for (const [id, source] of Object.entries(samples)) {
    const content = render("~~~" + id + " example\n" + source + "\n~~~");
    const block = content.blocks[0];
    assert.equal(block.language, id);
    assert.equal(block.code, source + "\n");
    const highlighted = highlightCode(block.code, id);
    assert.match(highlighted, /hljs-/, id);
    assert.ok(block.html.includes(highlighted), id);
  }
});

test("Vue 围栏高亮模板、脚本和样式，保留代码中的图片和标签为文本", () => {
  const code =
    '<template><img src="/api/session"></template>\n' +
    '<script setup>const text = "中文 & 英文";</script>\n' +
    "<style>em { color: red }</style>\n";
  const content = render("~~~vue\n" + code + "~~~", {
    documents: new Set(),
    allowDownload: false,
  });
  assert.equal(content.blocks[0].code, code);
  assert.match(content.html, /hljs-name/);
  assert.match(content.html, /language-javascript/);
  assert.match(content.html, /language-css/);
  assert.match(content.html, /中文 &amp; 英文/);
  assert.doesNotMatch(content.html, /<(?:template|img|script|style)\b/i);
});

test("无标记、未知语法或超长代码保留转义文本，行内路径不猜测语言", () => {
  const code = "<button>测试</button>\n";
  for (const id of ["", "custom", "constructor", "text"]) {
    const content = render("~~~" + id + "\n" + code + "~~~");
    assert.equal(content.blocks[0].code, code);
    assert.match(content.html, /&lt;button&gt;测试&lt;\/button&gt;/);
    assert.doesNotMatch(content.html, /<span|<button/);
  }
  const large = code + "x".repeat(maxHighlightLength) + "\n";
  const content = render("~~~html\n" + large + "~~~");
  assert.equal(content.blocks[0].code, large);
  assert.doesNotMatch(content.html, /hljs-tag|<button/);
  assert.equal(render("`src/App.vue`").blocks[0].code, undefined);
});

test("语言标签沿用标准语言名称，区分 Vue 和 HTML，未知语言保留原名", () => {
  assert.equal(codeLanguageLabel(), "代码");
  assert.equal(codeLanguageLabel("text"), "纯文本");
  assert.equal(codeLanguageLabel("VUE"), "Vue");
  assert.equal(codeLanguageLabel("html"), "HTML");
  assert.equal(codeLanguageLabel("ts"), "TypeScript");
  assert.equal(codeLanguageLabel("cs"), "C#");
  assert.equal(codeLanguageLabel("MyGrammar"), "MyGrammar");
});

test("语言菜单可插入代码或只替换现有围栏标记，保留附加信息与选区内容", () => {
  const source = "const a = 1;";
  for (const { id } of codeLanguages) {
    const { insert, anchor, head } = format(
      source,
      0,
      source.length,
      "fence",
      id,
    );
    assert.equal(render(insert).blocks[0].language, id);
    assert.equal(insert.slice(anchor, head), source);
  }
  for (const line of ["  ~~~~  js example.ts", "~~~js example.ts", "~~~"]) {
    const doc =
      line + "\n" + source + "\n~~~" + (line.includes("~~~~") ? "~" : "");
    const state = EditorState.create({
      doc,
      extensions: [markdown()],
      selection: {
        anchor: line.length + 1,
        head: line.length + 1 + source.length,
      },
    });
    const changes = languageChange(state, "typescript");
    assert.ok(changes);
    const after = state.update({ changes }).state;
    assert.equal(
      after.doc.line(1).text,
      line.includes("js")
        ? line.replace("js", "typescript")
        : line + "typescript",
    );
    assert.equal(
      after.sliceDoc(after.selection.main.from, after.selection.main.to),
      source,
    );
    assert.equal(languageChange(state, "bad\nlang"), undefined);
  }
});
