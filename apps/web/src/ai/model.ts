import type {
  AssistAction,
  AssistInput,
  Draft,
  Preview,
  EditorTarget,
  Scope,
  ReferenceSource,
  Suggestion,
  Destination,
  Adoption,
} from "./types";

// 按服务端给出的 UTF-16 原始范围拼接。仅将这份副本用于显示，签名、采纳和撤销仍使用原稿。
export function displayDraft(original: Draft, preview: Preview): Draft {
  if (!preview.redactionCount) return original;
  const range = preview.range;
  const safe = preview.redactedSource ?? "〔已隐藏敏感内容〕";
  if (
    !range ||
    range.start < 0 ||
    range.end > original.body.length ||
    range.start >= range.end
  )
    return { ...original, body: safe };
  return {
    ...original,
    body:
      original.body.slice(0, range.start) +
      safe +
      original.body.slice(range.end),
  };
}

export const serviceReasons: Record<string, string> = {
  ai_disabled: "平台尚未开启 AI 服务",
  ai_space_disabled: "当前空间尚未启用模型",
  ai_key_unavailable: "当前空间的模型密钥不可用",
  ai_book_disabled: "此文集已禁止使用 AI",
  ai_member_disabled: "当前账号在此团队无法使用 AI",
};
export const templateNames: Record<string, string> = {
  general: "通用文章",
  manual: "操作手册",
  technical: "技术方案",
  meeting: "会议纪要",
  weekly: "周报",
};
export const styleNames: Record<string, string> = {
  polish: "润色",
  correct: "纠错",
  concise: "精简",
  conversational: "口语化",
  steps: "整理成步骤",
  expand: "扩写",
  translate: "翻译（保留格式）",
  custom: "自定义",
};
export const scopeNames: Record<Scope, string> = {
  none: "不附带正文",
  auto: "光标前的上文",
  section: "当前小节",
  selection: "选中文字",
  document: "全文",
};
export const modeNames: Record<Destination, string> = {
  replace: "替换原范围",
  after: "插到原文后",
  insert: "插入光标处",
  append: "追加到文末",
  title: "仅更新标题",
  prepend: "仅在开头加入导语",
  replaceAll: "替换全文",
};
export function drafting(action: AssistAction) {
  return action === "generate" || action === "outline";
}
export function formatting(action: AssistAction) {
  return action === "format" || action === "normalize";
}
export function scopeChoices(action: AssistAction, target: EditorTarget) {
  const scopes: Scope[] = [];
  if (action === "continue") scopes.push("auto", "none");
  if (drafting(action)) scopes.push("none");
  if (target.selection) scopes.push("selection");
  if (action !== "continue") {
    if (target.section) scopes.push("section");
    if (target.body) scopes.push("document");
  }
  return scopes;
}
function defaultScope(action: AssistAction, target: EditorTarget): Scope | "" {
  return drafting(action)
    ? "none"
    : action === "continue"
      ? "auto"
      : target.selection
        ? "selection"
        : action === "normalize" && target.body
          ? "document"
          : "";
}
export function newPrompt(
  action: AssistAction,
  target: EditorTarget,
  title: string,
) {
  return {
    action,
    scope: defaultScope(action, target),
    topic:
      title.length <= 200 && !/^未命名|^新建文档$/.test(title) ? title : "",
    template: "general",
    style: action === "summary" ? "paragraph" : "polish",
    notes: "",
    previous: "",
    instruction: "",
    references: [] as ReferenceSource[],
    includeCursor: !!target.body,
  };
}
export type Prompt = ReturnType<typeof newPrompt>;

// 翻译沿用服务端已开放的自定义改写。兼容直接在自定义要求中指定译文语言的用法。
export function translating(form: Prompt) {
  if (form.action !== "rewrite") return false;
  if (form.style === "translate") return true;
  if (form.style !== "custom") return false;
  const request = form.instruction.trim();
  return (
    /^(?:请|帮我|请帮我)?(?:翻译|译[成为到至])|^(?:please\s+)?translate\b/i.test(
      request,
    ) ||
    /(?:将|把|原文|正文|全文|选区|内容|段落|文字)[^。！？\n]*?译[成为到至]/.test(
      request,
    )
  );
}
const translationRule =
  "按以下要求翻译自然语言，逐行输出 Markdown，保留原有空行、换行、缩进、标题层级、引用、列表编号、任务状态及行内格式标记。保护标记原样保留，不添加说明。";

export class AssistantFieldError extends Error {
  readonly field: "topic" | "instruction" | "overwrite" | "selected";
  constructor(field: AssistantFieldError["field"], message: string) {
    super(message);
    this.field = field;
  }
}

export function makeInput(
  form: Prompt,
  target: EditorTarget,
  version: number,
  instructionLimit = 500,
): AssistInput {
  const { action, scope, topic, instruction, style } = form;
  if (!scope || !scopeChoices(action, target).includes(scope))
    throw new Error("请选择要处理的原文范围。");
  const input: AssistInput = { version, action };
  if (scope !== "auto") input.scope = scope;
  if (scope === "selection" || scope === "section") input.range = target[scope];
  if (action === "continue")
    input.cursor =
      scope === "selection" ? target.selection!.end : target.cursor;
  if (drafting(action)) {
    if (!topic.trim())
      throw new AssistantFieldError("topic", "请填写写作主题。");
    input.topic = topic.trim();
    input.template = form.template;
    if (form.includeCursor) input.cursor = target.cursor;
  }
  if (action === "rewrite" || action === "summary") input.style = style;
  if (action !== "normalize" && instruction.trim())
    input.instruction = instruction.trim();
  if (translating(form)) {
    if (!input.instruction)
      throw new AssistantFieldError("instruction", "请填写翻译的目标语言。");
    if (input.range) {
      // 小节末尾通常包含与下一节之间的空行，留在范围外，避免模型删去分隔。
      let { start, end } = input.range;
      while (start < end && /[\r\n]/.test(target.body[start])) start++;
      while (end > start && /[\r\n]/.test(target.body[end - 1])) end--;
      if (start === end) throw new Error("请选择需要翻译的正文。");
      input.range = { start, end };
    }
    input.style = "custom";
    input.instruction = translationRule + "\n" + input.instruction;
    if (Array.from(input.instruction).length > instructionLimit)
      throw new AssistantFieldError(
        "instruction",
        `保留格式的翻译要求最多可填写 ${instructionLimit - translationRule.length - 1} 字。`,
      );
  }
  if (!formatting(action)) {
    if (
      (form.previous ||
        (action === "rewrite" && style === "custom") ||
        (action === "continue" && scope === "none")) &&
      !input.instruction
    )
      throw new AssistantFieldError("instruction", "请先填写具体的写作要求。");
    if (form.notes.trim()) input.notes = form.notes;
    if (form.previous) input.previous = form.previous;
    // 引用名只用于作者核对，服务端按权限与版本重新取文。
    if (form.references.length)
      input.references = form.references.map(
        ({ bookId, nodeId, source, version, range }) => ({
          bookId,
          nodeId,
          source,
          version,
          range,
        }),
      );
  }
  return input;
}

export function destinations(s: Suggestion): Destination[] {
  const { action, cursor } = s.input;
  if (action === "titles") return ["title"];
  if (action === "summary") return ["prepend"];
  if (action === "continue") return ["insert"];
  if (action === "rewrite") return ["replace", "after"];
  if (formatting(action)) return ["replace"];
  const modes: Destination[] = s.original.body
    ? ["append", "replaceAll"]
    : ["replaceAll"];
  if (cursor !== undefined) modes.unshift("insert");
  if (action === "generate") modes.push("title", "prepend");
  return modes;
}
export function newChoice(s: Suggestion) {
  return {
    mode: destinations(s)[0],
    titleIndex: 0,
    useTitle: false,
    useSummary: false,
    overwrite: false,
    selected: s.result.changes?.map((c) => c.index) ?? [],
  };
}
export type Choice = ReturnType<typeof newChoice>;
export function adoption(s: Suggestion, c: Choice): Adoption {
  const { input, result, original } = s;
  const request: Adoption = {
    input,
    candidate: result.candidate,
    ticket: result.ticket,
    mode: c.mode,
  };
  if (input.action === "titles") request.titleIndex = c.titleIndex;
  if (
    input.action === "generate" &&
    c.mode !== "title" &&
    c.mode !== "prepend"
  ) {
    request.useTitle = c.useTitle;
    request.useSummary = c.useSummary;
  }
  if (c.mode === "replaceAll" && original.body) {
    if (!c.overwrite)
      throw new AssistantFieldError("overwrite", "请先确认要替换全文。");
    request.overwrite = true;
  }
  if (c.mode === "replace" && result.changes?.length) {
    if (!c.selected.length)
      throw new AssistantFieldError("selected", "请至少选择一段改写。");
    request.selected = result.changes
      .filter((item) => c.selected.includes(item.index))
      .map((item) => item.index);
  }
  return request;
}
