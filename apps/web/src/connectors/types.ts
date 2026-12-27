export type Target = { spaceId: string; bookId: string; parentId: string };
export type Location = Target & {
  spaceName: string;
  bookName: string;
  path: string;
  role: string;
  archived: boolean;
  ancestors: string[];
  permissions: string[];
};
export type Rule = { project: string; target: Target; templateId: string };
export type Template = {
  id: string;
  name: string;
  description: string;
  body: string;
};
export type Connection = {
  id: string;
  name: string;
  client: string;
  status: string;
  expiresAt: string;
  lastUsedAt: string;
  version: number;
  scopes: Target[];
  permissions: string[];
  destination: Target;
  templateId: string;
  smart: boolean;
  rules: Rule[];
};
export type Policy = {
  enabled: boolean;
  openApi: boolean;
  personal: boolean;
  teams: boolean;
  maxConnections: number;
  maxDays: number;
  rate: number;
  writeRate: number;
  retentionDays: number;
  version: number;
  permissions: string[];
  users: string[];
  books: string[];
};
export type Overview = {
  connections: Connection[];
  locations: Location[];
  templates: Template[];
  policy: Policy;
};
export const permissions: Record<string, string> = {
  search: "搜索文档",
  read: "读取正文",
  create: "创建草稿",
  append: "追加内容",
  upload: "上传附件",
  update: "修改正文",
  folder: "创建目录",
  submit: "提交审核",
  publish: "发布文档",
};
export type Level = "team" | "platform";
export type Grant = Pick<
  Connection,
  "id" | "name" | "status" | "version" | "permissions" | "lastUsedAt"
> & { user: string };
export type EventRow = {
  target?: string;
  id: string;
  connectionId: string;
  connection: string;
  user: string;
  tool: string;
  state: string;
  bookId: string;
  spaceId: string;
  nodeId: string;
  createdAt: string;
  expiresAt: string;
  requestId: string;
  elapsed: number;
  redactions: number;
  version: number;
  action: string;
  attachments: number;
  code: string;
};
export type Proposal = {
  event: EventRow;
  latestVersion?: number;
  assets?: { id: string; name: string; image: boolean; added: boolean }[];
  path: string;
  beforeTitle: string;
  beforeBody: string;
  title: string;
  body: string;
  published: number;
  shares: number;
  bookShares: number;
  publicShares: number;
  team: boolean;
};
