import { test } from "node:test";
import assert from "node:assert/strict";
import { globSync, readFileSync } from "node:fs";
import { parse, type SFCTemplateBlock } from "vue/compiler-sfc";

type Children = NonNullable<SFCTemplateBlock["ast"]>["children"];
const web = "apps/web/src";
const authForms = new Set([
  web + "/team/Login.vue",
  web + "/account/Onboarding.vue",
  web + "/account/PasswordForm.vue",
]);
const layoutOwners = new Map([
  ["Toaster", web + "/App.vue"],
  ["SidebarProvider", web + "/components/WorkspaceLayout.vue"],
  ["SidebarInset", web + "/components/WorkspaceLayout.vue"],
  ["DialogContent", web + "/components/DialogLayout.vue"],
  ["AlertDialogContent", web + "/components/DialogLayout.vue"],
]);
const controls = new Set([
  "button",
  "input",
  "select",
  "datalist",
  "NativeSelect",
  "native-select",
  "NativeSelectOption",
  "NativeSelectOptGroup",
  "textarea",
  "dialog",
  "kbd",
  "hr",
  "option",
  "optgroup",
  "label",
  "progress",
  "meter",
  "table",
  "thead",
  "tbody",
  "tr",
  "td",
  "th",
  "fieldset",
  "summary",
  "details",
]);

function checkControls(filename: string, children: Children) {
  for (const node of children) {
    if (!("tag" in node)) continue;
    assert.ok(
      !controls.has(node.tag),
      `${filename}:${node.loc.start.line} 请从 components/ui 引入对应组件，替换 <${node.tag}>`,
    );
    const location = filename + ":" + node.loc.start.line;
    const owner = layoutOwners.get(node.tag);
    if (owner) assert.equal(filename, owner, location + " 请复用 " + owner);
    if (
      node.tag === "Button" &&
      !node.props.some(
        (p) =>
          /^(?:v-bind:|:)?class=/.test(p.loc.source) &&
          /\b(?:min-)?w-(?:\d|full|\[)/.test(p.loc.source),
      )
    ) {
      assert.doesNotMatch(
        node.loc.source,
        /<Spinner\b[^>]*\bv-if=[^>]*\/>(?!\s*<[\w.-]+\s[^>]*\bv-else\b)/,
        location + " 加载图标应替换原图标，或为按钮预留稳定宽度",
      );
    }
    if (filename === web + "/App.vue")
      assert.ok(
        !["Alert", "FormError"].includes(node.tag),
        location + " 应用外层不能插入占据页面高度的提示条",
      );
    if (authForms.has(filename))
      assert.ok(
        node.tag !== "FormError" &&
          !(
            node.tag === "Alert" &&
            node.props.some((p) => p.loc.source === 'variant="destructive"')
          ),
        location + " 身份验证失败用顶部 Toast，单字段校验用 FieldError",
      );
    if (node.tag === "form")
      assert.ok(
        node.props.some((p) => p.loc.source === "novalidate"),
        location + " 表单使用 FieldError 校验，关闭浏览器原生提示",
      );
    if (node.tag === "FormError")
      assert.ok(
        node.props.some((p) =>
          /^kind="(?:review|conflict|validation)"$/.test(p.loc.source),
        ),
        location +
          " 仅在需核对、冲突或整表校验时保留 FormError，普通结果使用 Toast",
      );
    if (node.tag === "Alert" && filename !== web + "/components/FormError.vue")
      assert.ok(
        !node.props.some((p) => p.loc.source === 'variant="destructive"'),
        location + " 提交失败使用 Toast，持续错误交给 FormError",
      );
    if (node.tag === "Toaster")
      assert.ok(
        node.props.some((p) => p.loc.source === 'position="top-center"'),
        location + " 全局消息固定在顶部居中",
      );
    for (const attr of node.props) {
      const raw = attr.loc.source;
      if (node.tag === "ListPagination")
        assert.doesNotMatch(
          raw,
          /^(?:v-if|v-show)=.*\b(?:loading|pending|error)\b|^(?:v-bind:|:)?class=.*\binvisible\b/,
          location + " 加载或失败时保留分页位置，统计未知时传入空值",
        );
      assert.doesNotMatch(
        raw,
        /^type=["'](?:date|datetime-local|time|month|week|color)["']$/,
        location + " 日期、时间等选择器使用公共组件",
      );
      assert.doesNotMatch(
        raw,
        /^role="(listbox|option|button|switch|combobox|dialog|tab|menuitem|checkbox)"$/,
        location + " 使用组件库提供的交互语义",
      );
      if (/^(?:v-bind:|:)?style=/.test(raw))
        assert.match(
          raw,
          /^:style="\{\s*fontSize:\s*(?:markdownFontSize\(zoom\)|'inherit')\s*\}"$/,
          location + " 业务层内联样式只允许正文缩放",
        );
      if (/^(?:v-bind:|:)?class=/.test(raw)) {
        if (
          ["DialogLayout", "SheetContent"].includes(node.tag) &&
          /^(?:v-bind:|:)class=/.test(raw)
        )
          assert.doesNotMatch(
            raw,
            /\b(?:max-|min-)?(?:h|w|size)-/,
            location + " 弹层尺寸请在打开时按任务确定，切换内容时保持稳定",
          );
        assert.doesNotMatch(
          raw,
          /\boverflow-(?:[xy]-)?(?:auto|scroll|overlay)\b/,
          location + " 请使用 ScrollArea 或包含该视口的布局组件",
        );
        if (
          node.props.some((p) => /^(?:v-bind:|:)?data-line=/.test(p.loc.source))
        )
          assert.doesNotMatch(
            raw,
            /\boverflow-(?:[xy]-)?(?:auto|scroll)\b/,
            location + " 普通正文块不应独立滚动，请只在表格和代码块内横滚",
          );
        if (["WorkspaceLayout", "DialogLayout"].includes(node.tag))
          assert.doesNotMatch(
            raw,
            /\boverflow(?:-y)?-(?:auto|scroll)\b/,
            location + " 请将滚动放在正文或列表内",
          );
        assert.doesNotMatch(
          raw,
          /(?:hover:|focus(?:-visible)?:|disabled:|data-\[state=|aria-\[|#[a-fA-F0-9]{6}|(?:bg|text|border)-(?:red|blue|green|emerald|slate|zinc|gray)-\d+)/,
          location + " 控件状态与颜色由 shadcn-vue 变体和语义主题负责",
        );
      }
      if (["Dialog", "AlertDialog", "Sheet"].includes(node.tag)) {
        assert.doesNotMatch(
          raw,
          /^v-if=|^open$/,
          location + " 保留弹层组件并使用响应式 open",
        );
      }
    }
    checkControls(filename, node.children);
  }
}

test("业务页面使用组件库控件，不单独编写样式块", () => {
  const files = globSync("apps/web/src/**/*.vue", {
    exclude: ["apps/web/src/components/ui/**"],
  });
  assert.ok(files.includes("apps/web/src/App.vue"));
  for (const filename of files) {
    const { descriptor, errors } = parse(readFileSync(filename, "utf8"), {
      filename,
    });
    assert.doesNotMatch(
      descriptor.scriptSetup?.content ?? "",
      /ui\/native-select\b/,
      filename + " 业务下拉使用 Select 或 OptionSelect",
    );
    assert.deepEqual(errors, []);
    assert.equal(
      descriptor.styles.length,
      0,
      `${filename} 请使用组件变体与布局工具类`,
    );
    if (descriptor.template?.ast)
      checkControls(filename, descriptor.template.ast.children);
  }
});

test("全局提示只挂载一次，业务反馈由公共入口发送", () => {
  const files = globSync([web + "/**/*.vue", web + "/**/*.ts"], {
    exclude: [web + "/components/ui/**", web + "/lib/feedback.ts"],
  });
  assert.ok(files.includes(web + "/App.vue"));
  for (const file of files) {
    const source = readFileSync(file, "utf8");
    if (file === web + "/App.vue")
      assert.equal(source.match(/<Toaster\b/g)?.length, 1);
    assert.doesNotMatch(
      source,
      /\bfrom\s+["']vue-sonner["']/,
      file + " 请从 @/lib/feedback 引入 toast",
    );
  }
});

test("即时编辑的 Markdown 块与阅读正文遵守相同的滚动规则", () => {
  const source = readFileSync(web + "/editor/live.ts", "utf8");
  assert.doesNotMatch(source, /\boverflow-(?:[xy]-)?(?:auto|scroll)\b/);
});

test("检查可识别模拟控件、弹层立即销毁、绕过公共布局和覆盖状态的写法", () => {
  for (const bad of [
    '<div role="option"/>',
    '<Dialog v-if="opened" open/>',
    '<Button class="hover:bg-red-600"/>',
    '<Card :style="{top:y}"/>',
    "<div :style=\"{ fontSize: zoom + '%' }\"/>",
    '<Toaster position="top-center"/>',
    '<form @submit.prevent="save"/>',
    '<FormError :message="error"/>',
    '<Alert variant="destructive"/>',
    "<DialogContent/>",
    "<SidebarProvider/>",
    '<DialogLayout class="overflow-y-auto"/>',
    '<ListPagination v-if="!loading"/>',
    '<Button><Spinner v-if="busy" />保存</Button>',
    `<DialogLayout :class="large ? 'sm:max-w-5xl' : 'sm:max-w-lg'"/>`,
    `<SheetContent :class="{ 'h-96': loading }"/>`,
    '<div :data-line="start" class="overflow-x-auto"/>',
    '<section class="md:overflow-y-auto"/>',
    '<NativeSelect v-model="scope"/>',
    '<Input type="datetime-local"/>',
  ]) {
    const { descriptor } = parse("<template>" + bad + "</template>");
    assert.throws(() =>
      checkControls("示例", descriptor.template!.ast!.children),
    );
  }
});
