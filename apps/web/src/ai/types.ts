export const actionNames = {
  generate: "生成文章",
  outline: "列提纲",
  continue: "从这里续写",
  rewrite: "改写选段",
  summary: "提炼摘要",
  titles: "拟标题",
  format: "智能排版",
  normalize: "本地整理",
} as const;
export type AssistAction = keyof typeof actionNames;
export type Range = { start: number; end: number };
export interface ReferenceSource {
  bookId: string;
  nodeId: string;
  source: "published" | "draft";
  version: number;
  range?: Range;
  title: string;
}
export interface Service {
  enabled: boolean;
  host: string;
  model: string;
  reason?: string;
  revision: string;
}
export interface Availability {
  version: number;
  service: Service;
  actions: AssistAction[];
  templates: string[];
  styles: string[];
  limits: {
    topic: number;
    instruction: number;
    sourceBytes: number;
    references: number;
    continueChars: number;
  };
}
export type Scope = "selection" | "section" | "document" | "none" | "auto";
export interface AssistInput {
  action: AssistAction;
  version: number;
  scope?: Exclude<Scope, "auto">;
  range?: Range;
  cursor?: number;
  topic?: string;
  template?: string;
  style?: string;
  instruction?: string;
  notes?: string;
  previous?: string;
  references?: Omit<ReferenceSource, "title">[];
}
export interface Preview {
  redactionCount: number;
  instructionRedactionCount: number;
  redactedSource?: string;
  local: boolean;
  service: Service;
  range?: Range;
  system: string;
  prompt: string;
  sourceBytes: number;
  previewToken: string;
  expiresAt: number;
}
export interface Proposal {
  redactionCount: number;
  candidate: {
    title?: string;
    body?: string;
    summary?: string;
    titles?: string[];
  };
  ticket: string;
  changes?: { index: number; before: string; after: string }[];
  expiresAt: number;
}
export type Destination =
  | "insert"
  | "append"
  | "title"
  | "prepend"
  | "replaceAll"
  | "replace"
  | "after";
export interface Adoption {
  input: AssistInput;
  candidate: Proposal["candidate"];
  ticket: string;
  mode: Destination;
  useTitle?: boolean;
  useSummary?: boolean;
  titleIndex?: number;
  overwrite?: boolean;
  selected?: number[];
}
export interface Draft {
  id: string;
  version: number;
  title: string;
  body: string;
}
export type MergedDraft = Draft & { undoVersion: number };
export type EditorTarget = {
  cursor: number;
  selection?: Range;
  section?: Range;
  body: string;
};
export interface DraftBridge {
  prepare: (id: string) => Promise<Draft>;
  matches: (draft: Draft) => boolean;
  write: (
    before: Draft,
    operation: (signal: AbortSignal) => Promise<Draft>,
  ) => Promise<Draft>;
  revert: (draft: MergedDraft, original: Draft) => Promise<Draft>;
}
export type Suggestion = {
  input: AssistInput;
  preview: Preview;
  result: Proposal;
  original: Draft;
  references: ReferenceSource[];
};
