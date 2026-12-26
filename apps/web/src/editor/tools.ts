import {
  Bold,
  Italic,
  Strikethrough,
  Code,
  Highlighter,
  Quote,
  List,
  ListOrdered,
  ListChecks,
  Link,
  ImagePlus,
  Table2,
  SquareCode,
  Workflow,
  Paperclip,
  Minus,
  Heading1,
  Heading2,
  Heading3,
  Heading4,
  Heading5,
  Heading6,
  Pilcrow,
  Search,
  FileText,
  PenLine,
  Sparkles,
} from "@lucide/vue";
import type { Format } from "./commands";
export type Action =
  | Format
  | "attach"
  | "find"
  | "formatCode"
  | "docLink"
  | "rename"
  | "extract"
  | "undo"
  | "redo"
  | "aiContinue"
  | "aiOutline"
  | "aiRewrite";
type Tool = { id: Action; name: string; icon: typeof Bold };
export const paragraphs: Tool[] = [
  { id: "paragraph", name: "正文", icon: Pilcrow },
  ...[Heading1, Heading2, Heading3, Heading4, Heading5, Heading6].map(
    (icon, i) => ({
      id: ("h" + (i + 1)) as Format,
      name: "标题 " + (i + 1),
      icon,
    }),
  ),
];
export const inline: Tool[] = [
  { id: "bold", name: "加粗", icon: Bold },
  { id: "italic", name: "斜体", icon: Italic },
  { id: "strike", name: "删除线", icon: Strikethrough },
  { id: "code", name: "行内代码", icon: Code },
  { id: "mark", name: "高亮", icon: Highlighter },
];
const lists: Tool[] = [
  { id: "quote", name: "引用", icon: Quote },
  { id: "bullet", name: "无序列表", icon: List },
  { id: "ordered", name: "有序列表", icon: ListOrdered },
  { id: "task", name: "任务列表", icon: ListChecks },
];
const inserts: Tool[] = [
  { id: "link", name: "插入链接", icon: Link },
  { id: "image", name: "插入图片", icon: ImagePlus },
  { id: "table", name: "插入表格", icon: Table2 },
  { id: "fence", name: "代码块", icon: SquareCode },
  { id: "mermaid", name: "插入流程图", icon: Workflow },
];
export const groups = [inline, lists, inserts];
export const more: Tool[] = [
  { id: "attach", name: "上传附件", icon: Paperclip },
  { id: "docLink", name: "引用文档", icon: FileText },
  { id: "rule", name: "分隔线", icon: Minus },
  { id: "find", name: "文内查找与替换", icon: Search },
  { id: "rename", name: "修改文档标题", icon: PenLine },
  { id: "extract", name: "提取首个一级标题", icon: Heading1 },
];
export const slashTools: Tool[] = [
  ...paragraphs.slice(1, 4),
  { id: "aiContinue", name: "AI 续写", icon: Sparkles },
  { id: "aiOutline", name: "AI 列提纲", icon: Sparkles },
  ...lists,
  ...inserts,
  ...more.slice(0, 3),
  ...inline,
  ...paragraphs.slice(4),
];
export const selectionTools: Tool[] = [
  ...inline,
  inserts[0],
  { id: "aiRewrite", name: "AI 改写", icon: Sparkles },
];
