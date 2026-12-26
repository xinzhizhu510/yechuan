# 页川 · AI 写作助手后端对接

编辑器右栏、整篇对照抽屉和管理页面已接入。使用入口见[AI 写作与排版](../../README.md#ai-写作与排版)。相关接口见[智能排版与本地整理](ai-format.md)、[排版脱敏规则](ai-redaction.md)、[模型设置与用量](ai-settings.md)和[服务接入约束](ai-provider.md)。

## 接入顺序

1. 等当前文档保存完成，固定账号、空间、文集、节点、草稿版本和选区。未保存的新文档先通过普通文档接口建稿。助手不会自动保存输入框内容。
2. 读取助手状态，选择动作及材料。请求发送预览，展示接收域名、模型、原文范围和实际发送的文字。作者确认后发起生成。
3. 只展示完整结果提供的采纳操作。可保留最近 3 份候选在当前页面内存中。需要继续修改时，把上一版文字放到 `previous`，填写 `instruction`，重新走预览和确认。后端不保存会话历史。
4. 选好目标位置后，调用 `/plan` 获取完整合并稿，按原文和合并稿展示差异。点击采纳时调用 `/apply`，服务端直接保存一次新草稿。编辑器应更新内容、基准版本和撤销记录，避免再次触发同一份自动保存。
5. 账号、文档、空间、权限变化时取消请求，清理旧结果。生成期间本地有未保存的改动时先保存并重新核对，禁止把迟到结果套到新文本上。后端只看得到服务器版本。

## 公共约定

路径前缀为 `/api/books/{bookId}/nodes/{nodeId}/assist`。所有接口使用同源会话 Cookie。推荐带 `X-Expected-User`，团队请求指定 `X-Space-Id`，缺省使用本人的个人空间。POST 使用 `Content-Type: application/json` 和 `X-Operation-Id`。每一步使用不同的小写 UUID，重试同一次网络操作保留原值。响应禁止缓存。

| 方法与后缀       | 用途                             | 调用模型                  | 写入文档   |
| ---------------- | -------------------------------- | ------------------------- | ---------- |
| GET 无后缀       | 当前可用性、草稿版本、动作与限制 | 否                        | 否         |
| POST `/preview`  | 预览目标和实际材料               | 否                        | 否         |
| POST `/generate` | 作者确认预览后生成候选           | 除 `normalize` 外调用一次 | 否         |
| POST `/plan`     | 核对采纳后的完整草稿             | 否                        | 否         |
| POST `/apply`    | 确认并保存                       | 否                        | 新草稿一版 |

GET 返回 `version`、`service`、`actions`、`templates`、`styles`、`limits`。`service` 包含 `enabled`、`host`、`model`、`revision` 和停用时的 `reason`。仅编辑者可用。`actions` 列出协议支持的动作，服务停用时只展示 `normalize`。页面不要将模型密钥、完整地址或自定义系统指令传入写作接口。

## 1. 发送预览

`POST /preview` 直接提交输入对象。下面用智能排版举例，`version` 指已保存的草稿版本。

```json
{
  "action": "format",
  "version": 12,
  "scope": "document",
  "instruction": "整理成操作手册，区分二级标题和有序步骤。"
}
```

| action      | 要求与可选项                                                | 候选字段             | 采纳 mode                                |
| ----------- | ----------------------------------------------------------- | -------------------- | ---------------------------------------- |
| `format`    | 整行选区、小节或全文，可填排版要求                          | `body`               | `replace`                                |
| `normalize` | 整行选区、小节或全文，仅本地整理与脱敏，无需开通 AI         | `body`               | `replace`                                |
| `generate`  | 必填 `topic`，可选 `template`、`notes`、`cursor` 和显式原文 | `title,summary,body` | `append,insert,replaceAll,title,prepend` |
| `outline`   | 主题与模板同上，调整提纲后可用作起草的 `notes`              | `body`               | `append,insert,replaceAll`               |
| `rewrite`   | 必选原文，可选 `style`                                      | `body`               | `replace,after`                          |
| `continue`  | 必填 `cursor`，默认上文为空时需填 `instruction`             | `body`               | `insert`                                 |
| `summary`   | 必选原文，`style` 为 `paragraph` 或 `bullets`               | `summary`            | `prepend`                                |
| `titles`    | 必选原文                                                    | `titles`，3 个标题   | `title`，另传 `titleIndex`               |

- `scope` 取 `selection`、`section`、`document`、`none`。前两种由页面提供精确 `range`。`document` 显式使用全文。起草和提纲默认不带正文。续写省略 `scope` 时向前读取最近的井号标题至光标，最多 1,500 个字符。可改用光标前指定范围，或 `none` 配合要求。
- `cursor` 和 `range.start/end` 使用保存原文的 UTF-16 单元偏移，从 0 起算，包含起点、不包含终点。不要先转换换行符。不得切开代理对、CRLF、代码、表格、链接或附件。`insert` 在预览时的光标位置插入。
- `topic` 最多 200 字，`instruction` 最多 500 字，`notes` 为自填材料，`previous` 为上次候选正文或提纲，传入时须同时给出新要求。除排版外均可传补充材料和引用。原文、输入材料及引用合计最多 24,000 UTF-8 字节，超限需分节处理。本地整理沿用单篇 1 MiB 限制。
- `template` 支持 `general` 通用、`manual` 手册、`technical` 技术方案、`meeting` 纪要、`weekly` 周报。改写 `style` 支持 `polish` 润色、`correct` 纠错、`concise` 精简、`conversational` 口语化、`steps` 整理步骤、`expand` 扩写和 `custom` 自定义。自定义要求必填。
- 起草和提纲默认采用通用模板，改写默认润色，摘要默认短导语。标题、正文中的一级标题各自独立。

**引用其他文档**　可复用当前空间搜索结果作为选择器。最多 5 篇不同文档，不能引用自身。下面的示例只带来源的前 20 个 UTF-16 单元。

```json
{
  "action": "generate",
  "version": 12,
  "template": "manual",
  "topic": "将已有资料整理为入门指南",
  "references": [
    {
      "bookId": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
      "nodeId": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
      "source": "published",
      "version": 3,
      "range": { "start": 0, "end": 20 }
    }
  ]
}
```

省略引用的 `range` 表示主动引用整篇正文。`published` 仅取当前发布版，`draft` 仅取有编辑权的最新草稿。禁止读取历史版、归档、回收站、访客分享和禁用 AI 的来源文集。跨文集还检查目标读者能否访问所选来源，动态分享可能扩大可见范围时拒绝。服务端再次从库中取文，不接受客户端提供的授权结论。不会附带来源标题、评论、附件内容和未选文档。

**预览返回值**　`service` 与 GET 一致。`local` 为本地标记，`sourceBytes` 为原始素材字节数，`range` 为实际读入的当前文档区间。`system` 和 `prompt` 是将要发送的两条消息，后者为 JSON 字符串，页面可解析展示。代码、图片、地址等用临时标记保护。智能排版的 `source` 是含有编号、类型、可选文本与建议样式的数组，锁定块隐藏正文。`local: true` 时两条消息为空。

`redactionCount` 是原文范围内替换的凭据数量，`instructionRedactionCount` 是外发前从排版要求中替换的数量。两者独立计数，未命中时为 0。命中正文时，`redactedSource` 提供脱敏后的所选原文，供本地预览及对照使用，不能把它附加到模型输入中。页面仅替换显示副本中的原始 `range`，撤销和版本校验保留原稿。只处理包含凭据的完整保护块时，即使选择 `format`，也会在服务端本地脱敏，不消耗模型调用额度。展示外发内容时使用响应中的消息，不得从原文回填。自动检测可能遗漏自定义字段，仍须提示作者核对。

`previewToken` 绑定当前会话、账号、空间、文档版本、引用、输入、服务版本和实际发送内容。`expiresAt` 是 Unix 秒，预览和候选各自有效 15 分钟。后端只保留进程内签名密钥，重启后需重新预览。多实例部署时，同一流程应固定到同一个应用实例。

## 2. 生成与停止

`POST /generate` 原样带回第一步的输入和预览票据。

```json
{
  "input": {
    "action": "format",
    "version": 12,
    "scope": "document",
    "instruction": "整理成操作手册，区分二级标题和有序步骤。"
  },
  "previewToken": "替换为预览响应中的值",
  "confirmed": true
}
```

默认 JSON 响应含 `candidate`、`ticket`、`expiresAt` 和 `redactionCount`。排版候选 `candidate.body` 已将识别到的凭据替换为 `*****`。仅处理选区时，`/plan` 和 `/apply` 返回的完整草稿仍含选区外的原文。可独立采纳的改写另有 `changes`，每项含原文段落编号 `index` 和 `before,after`。仅当多段普通文本能按顺序稳定对应时返回。缺少 `changes` 时展示整个范围的差异。

流式模式用同源 `fetch` POST，设置 `Accept: text/event-stream`，按 SSE 事件边界解码 UTF-8。先判断 HTTP 状态和响应类型。流开启前的错误仍返回标准 JSON。

| 事件       | data 中的 JSON           | 页面处理                                           |
| ---------- | ------------------------ | -------------------------------------------------- |
| `start`    | `action,requestId`       | 启用停止操作                                       |
| `delta`    | `text`                   | 追加为纯文本临时预览，不能作为可信 HTML 渲染       |
| `progress` | `bytes`                  | 排版、整篇起草、拟标题等结构化输出仅显示累计字节数 |
| `done`     | 与完整 JSON 响应相同     | 用校验还原后的候选替换临时内容，此时才允许采纳     |
| `error`    | `code,message,requestId` | 停止并清除本次半成品，保留上一份完整候选           |

使用 `AbortController.abort()` 停止。未收到 `done` 的流均不可采纳。单次生成最多 90 秒，不自动重试。已经发出的调用可能产生费用。操作号重复返回 `409 duplicate`，不会重新扣次。主动重新生成使用新操作号，仍需有效预览和确认。

## 3. 对比与采纳

`POST /plan` 和 `POST /apply` 共用下列输入。`/plan` 可省略 `confirmed`。不要修改 `candidate` 或只传其中一部分。手工调整候选可以先用 `previous` 继续修改，或由作者复制到普通编辑器中自行编辑保存。

```json
{
  "input": {
    "action": "format",
    "version": 12,
    "scope": "document",
    "instruction": "整理成操作手册，区分二级标题和有序步骤。"
  },
  "candidate": { "body": "## 部署流程\n\n1. 备份\n2. 启动服务" },
  "ticket": "替换为生成响应中的值",
  "mode": "replace",
  "confirmed": true
}
```

- `replace` 替换原范围。多段改写可另传 `selected: [0,2]`，只能使用 `changes` 已列出的编号，省略表示全部采纳。`after` 将整份改写附在选区后，复制受保护结构会被拒绝。
- `insert` 在原光标处插入。`append` 追加到文末。`replaceAll` 覆盖非空正文时还必须传 `overwrite: true`。起草可用 `useTitle`、`useSummary` 选择同时采用标题或导语。
- `title` 只更新文档标题，拟标题须传 `titleIndex`，从 0 到 2。`prepend` 只将导语放在正文开头。每次采纳后版本会前进，原票据无法二次写入。

两个端点返回 `id,title,body,version,undoVersion`。核对接口的 `version` 为 0，`undoVersion` 是基准版本。采纳响应的 `version` 是已保存的新版本。采纳不会提交审核、替换待审快照或发布。要撤销已保存修改，调用现有 `POST /api/books/{bookId}/nodes/{nodeId}`，提交 `{"action":"revert","version":13,"targetVersion":12}`。其中 `version` 必须是刚采纳后仍未变化的最新版本，`targetVersion` 使用 `undoVersion`。

## 4. 异常与冲突

| HTTP          | 常见 code                                                                                                                     | 建议                                               |
| ------------- | ----------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------- |
| 400           | `invalid_ai_input,ai_range,ai_sensitive`                                                                                      | 调整选区、移除凭据或补齐要求                       |
| 401、403、404 | `session_changed,ai_forbidden,ai_member_disabled,ai_book_disabled,ai_reference_disabled,ai_reference_audience,node_not_found` | 清除失权材料，刷新身份与可用性                     |
| 409           | `version_conflict,ai_reference_changed,ai_confirmation_changed,ai_policy_changed`                                             | 对照最新稿，重选来源和范围，重新预览               |
| 409           | `ai_unchanged`                                                                                                                | 无需保存                                           |
| 413           | `ai_source_limit,ai_body_limit`                                                                                               | 分节或缩小范围                                     |
| 422           | `ai_invalid_output`                                                                                                           | 候选结构不安全或不合规，原文未修改，可改用本地整理 |
| 429           | `ai_busy,ai_quota`                                                                                                            | 等待当前调用完成或额度恢复，保留普通编辑           |
| 5xx           | 见[服务错误列表](ai-provider.md)                                                                                              | 保留本地内容，按请求编号排查，避免自动重发         |

端到端可执行示例见 [scripts/ai-smoke.mjs](../../scripts/ai-smoke.mjs)。该脚本只由 `make smoke` 在独立测试库和测试模型上运行。
