# 页川 · 文档评论与讨论页面对接文档

[下载 OpenAPI 3.0.3 接口文件](comments.openapi.json)，可导入 Apifox 或 Swagger。建议将「评论」放在文档右侧栏，与「大纲」并列。列表每一项是一条讨论，展开后加载其回复。

## 两个版本号分别用在哪里

| 字段              | 来源与用途                                                                                                   |
| ----------------- | ------------------------------------------------------------------------------------------------------------ |
| `documentVersion` | 讨论绑定的已保存文档版本。发起内部讨论传最新保存版本，发起发布版讨论传当前发布版本。讨论创建后该值保持不变。 |
| `version`         | 讨论自身的版本。新讨论从 1 开始，每次回复、解决或重新打开都加 1。提交这三类操作时传讨论最新的 `version`。    |

假设文档发布版是第 5 版，编辑者已保存到第 7 版。编辑者可在第 7 版发起内部讨论，也可切到第 5 版参与发布版讨论。阅读者只能看第 5 版的发布版讨论。发布第 7 版后，第 7 版原有的内部讨论仍仅编辑成员可见，第 5 版的讨论仅编辑成员可回看。

## 可见范围与按钮

| 角色                       | 查看、发起和回复                                                                            | 解决与重新打开                 |
| -------------------------- | ------------------------------------------------------------------------------------------- | ------------------------------ |
| 所有者、文集管理员、编辑者 | 可查看和回复全部可见历史讨论。在最新保存版本发起 `internal`，在当前发布版本发起 `published` | 可管理文档内的所有讨论         |
| 已登录且有阅读权的阅读者   | 仅限当前已发布版本的 `published` 讨论                                                       | 仅可操作自己发起且仍可见的讨论 |
| 外部分享访客               | 分享凭证不能访问评论接口                                                                    | 不展示入口                     |

- `open` 允许回复和解决，`resolved` 允许重新打开。归档文集只读，禁用所有写操作。目录、回收站文档和对当前用户不可见的文档没有评论入口。
- 阅读者看不到未发布或已下线文档的讨论。切换账号、文集、文档或版本时取消旧请求，丢弃迟到响应。撤权时清空相关讨论、选区和输入，避免泄露原文。
- 建议为编辑者默认选中「内部讨论」。选择「发布版讨论」时明确标注「有阅读权的成员可见」，并加载发布快照，防止把草稿内容发到发布版讨论。

## 接口总览

下表用 `B` 代表 `/api/books/{book}/nodes/{node}/comments`。`book` 是文集 ID，`node` 是文档 ID，`id` 是讨论 ID。文集、文档、讨论、回复和账号的 ID 均为 32 位小写十六进制字符串，时间为 UTC RFC 3339 字符串。成功返回 HTTP 200 和 JSON 对象。

| 方法 | 路径             | 请求                                                 | 响应              |
| ---- | ---------------- | ---------------------------------------------------- | ----------------- |
| GET  | `B`              | 分页与可选筛选                                       | 讨论分页          |
| POST | `B`              | `scope`、`documentVersion`、`content`、可选 `anchor` | 新讨论            |
| GET  | `B/{id}`         | 无                                                   | 讨论详情          |
| GET  | `B/{id}/replies` | 分页                                                 | 回复分页          |
| POST | `B/{id}/replies` | `version`、`content`                                 | `{thread, reply}` |
| POST | `B/{id}/resolve` | `{"version":2}`                                      | 已解决的讨论      |
| POST | `B/{id}/reopen`  | `{"version":3}`                                      | 重新打开的讨论    |

使用同源登录 Cookie。项目 [get / post](../apps/web/src/api.ts) 会自动添加 `/api`，传入路径从 `/books/` 开始。POST 不接受查询参数，使用 `Content-Type: application/json`，请求体最多 64 KiB。每次独立操作使用新的 `X-Operation-Id`。现有封装以 `crypto.randomUUID()` 生成操作号，设置当前账号后自动发送 `X-Expected-User`。

## 加载列表与回复

- `GET B?documentVersion=7&scope=internal&state=open&page=1&pageSize=20` 查询第 7 版未解决的内部讨论。`scope` 可取 `internal` 或 `published`，`state` 可取 `open` 或 `resolved`，`documentVersion` 为正整数。省略筛选条件时返回当前账号可见的全部讨论。阅读者按 `internal` 筛选会收到 403，请省略 `scope` 或指定 `published`。
- 讨论按 `updatedAt`、`id` 倒序排列。回复、解决和重新打开都会影响排序，写入成功后按当前筛选刷新列表。切换筛选或每页条数时回到第 1 页。
- `GET B/{id}/replies?page=1&pageSize=20` 只接受分页参数，按 `createdAt`、`id` 升序排列。`items` 中每项与下方 `reply` 的结构相同，首条评论属于讨论本身，不计入 `replyCount`。
- 两个列表默认 `page=1`、`pageSize=20`，每页 1～100 条。查询参数 `page` 和 `documentVersion` 取值范围为 1～4294967295。省略空参数，每个参数只传一次。超出末页返回空数组和真实总数。

```json
{ "items": [], "total": 1, "page": 2, "pageSize": 20 }
```

## 从发起到重新打开

### 1. 发起讨论

`POST B` 必须显式提交 `scope`。评论和回复的 `content` 均为纯文本，去除首尾空白后需有 1～2000 个 Unicode 字符，支持换行，禁止空字符 U+0000。页面使用文本插值展示，禁止直接渲染 HTML。创建整篇讨论时省略 `anchor` 或传 `null`。

```json
{
  "scope": "internal",
  "documentVersion": 7,
  "content": "这里的 3 天包含周末吗？",
  "anchor": {
    "start": 3,
    "end": 9,
    "quote": "预计 3 天"
  }
}
```

此例的 Markdown 原文为 `📦 预计 3 天到货。`。`start` 和 `end` 使用从 0 开始的 UTF-16 偏移，左闭右开。`📦` 占两个 UTF-16 单元，加上一个空格，选区从 3 开始。必须满足 `body.slice(start, end) === quote`，`quote` 长度为 1～500 个 Unicode 字符。偏移须落在原文范围内，不能拆开代理对。

取[文档接口](../apps/web/src/library/api.ts)中对应版本的原始 `body` 计算偏移，保留换行、空格和 Markdown 标记。内部讨论遇到未保存修改时先完成保存，再核对选区。历史讨论仅在原版本且引文匹配时高亮。跨版本可展示原引文，并提供查看对应版本的入口。

### 2. 展示讨论

创建、详情、解决、重新打开，以及列表中的单条讨论使用同一结构。以下为新建成功后的讨论。

```json
{
  "id": "b8c6636b6931421d9c546c54ba0c2e17",
  "authorId": "797c2ddc0998412f98d6873108450279",
  "authorName": "林乔",
  "content": "这里的 3 天包含周末吗？",
  "scope": "internal",
  "documentVersion": 7,
  "anchor": {
    "start": 3,
    "end": 9,
    "quote": "预计 3 天"
  },
  "state": "open",
  "version": 1,
  "replyCount": 0,
  "createdAt": "2026-12-25T08:00:00Z",
  "updatedAt": "2026-12-25T08:00:00Z",
  "resolvedAt": null,
  "resolvedById": "",
  "resolvedByName": ""
}
```

`authorId` 与当前会话账号 ID 用于判断发起者。使用 `authorName` 展示姓名。未解决时 `resolvedAt` 为 `null`，`resolvedById`、`resolvedByName` 为空字符串。

### 3. 回复与状态变更

在 `POST B/{id}/replies` 中传最新讨论版本和回复正文。成功后用 `thread` 更新讨论，用 `reply` 展示新回复，按回复 ID 去重。

```json
{
  "version": 1,
  "content": "按工作日计算，我会补上说明。"
}
```

```json
{
  "thread": {
    "id": "b8c6636b6931421d9c546c54ba0c2e17",
    "authorId": "797c2ddc0998412f98d6873108450279",
    "authorName": "林乔",
    "content": "这里的 3 天包含周末吗？",
    "scope": "internal",
    "documentVersion": 7,
    "anchor": {
      "start": 3,
      "end": 9,
      "quote": "预计 3 天"
    },
    "state": "open",
    "version": 2,
    "replyCount": 1,
    "createdAt": "2026-12-25T08:00:00Z",
    "updatedAt": "2026-12-25T08:03:00Z",
    "resolvedAt": null,
    "resolvedById": "",
    "resolvedByName": ""
  },
  "reply": {
    "id": "705883e04443434bb42cdf3d62e49bdb",
    "authorId": "b03fdeab160548dfa155a6094dbc3918",
    "authorName": "周梧",
    "content": "按工作日计算，我会补上说明。",
    "createdAt": "2026-12-25T08:03:00Z"
  }
}
```

此时讨论版本已更新为 2。调用 `POST B/{id}/resolve` 传 `{"version":2}`，成功后 `state` 变为 `resolved`，`version` 升至 3，并返回解决人和解决时间。继续调用 `POST B/{id}/reopen` 传 `{"version":3}`，成功后 `state` 回到 `open`，`version` 升至 4，清空解决人和解决时间，已有回复保留。

## 错误与恢复

按 HTTP 状态和 `code` 处理，使用 `message` 提示，排查时提供 `requestId`。

```json
{
  "code": "comment_conflict",
  "message": "讨论已更新，请刷新后再操作",
  "requestId": "f41282d08f1e4f7bbab54662"
}
```

| HTTP      | code                                                                   | 页面处理                                                 |
| --------- | ---------------------------------------------------------------------- | -------------------------------------------------------- |
| 400       | `invalid_anchor`                                                       | 保留评论内容，重读对应版本并重新选区                     |
| 400       | `invalid_comment`、`invalid_page`、`invalid_json`、`missing_operation` | 检查字段、筛选、分页、正文和操作号                       |
| 401       | `unauthenticated`、`session_changed`                                   | 清空账号相关状态，重新登录                               |
| 403       | `comment_forbidden`、`archived`、`origin`                              | 重新核对权限和归档状态，撤销无权使用的操作，检查同源入口 |
| 404       | `comment_not_found`、`node_not_found`、`book_not_found`、`not_found`   | 对象不存在或已不可见，清除对应内容并刷新可见范围         |
| 409       | `document_conflict`                                                    | 保留输入，重新读取文档，让用户核对版本、范围和引文       |
| 409       | `comment_conflict`、`comment_state`                                    | 保留输入，重新获取讨论详情和回复，按最新状态提示用户确认 |
| 409       | `duplicate`                                                            | 同一操作号已处理，刷新对应列表或详情核实                 |
| 413 / 415 | `payload_too_large`、`media_type`                                      | 缩小请求体，检查 JSON 请求头                             |
| 500 / 503 | `internal_error`、`unavailable`                                        | 同一权限及目标下可以保留上次读取结果，退避重试读取       |

提交期间禁用对应按钮。网络中断、写入超时或写后刷新失败时，先重新读取列表、详情或回复核实结果。不要自动生成新的操作号重发写请求。
