# 页川管理后台 · 存量文件迁移页面对接文档

页面入口位于「文件存储 → 存量文件迁移」，仅向系统管理员（`session.user.admin === true`）展示。可通过 `#admin/storage/migrations` 打开列表，或在其后追加 `/<任务 ID>` 查看进度和失败明细。文集所有者和文集管理员没有额外的系统权限。

[下载 OpenAPI 3.0.3 接口文件](storage-migration.openapi.json)，可导入 Apifox 或 Swagger。联调时使用测试服务地址和已登录的系统管理员会话，示例中的配置版本需要替换成实际预览值。

## 接入顺序

1. 打开页面时读取 `GET /api/admin/storage` 和任务列表。选择来源和目标后获取预览。若预览的 `activeId` 非空，直接查询该任务并恢复进度展示，两个方向共用一个执行名额。
2. 展示方向、图片和附件数、导入原件数、总大小、新上传文件的默认去向。仅在 `configured && !activeId && totalFiles > 0` 且没有在途写请求时允许开始。切换方向后清空旧预览，丢弃迟到的结果。
3. 用户确认后提交方向和本次预览的 `version`。响应表示已受理，以返回的任务清单统计为准。预览不会锁定数据，期间有新上传时数量可能变化。
4. 根据任务 ID 串行轮询详情，建议每 1～2 秒一次。关闭页面可停止轮询，服务仍会执行。网络中断或 5xx 时保留最后一次进度并退避重查。收到终态后停止轮询，刷新两个方向的预览、任务列表及存储配置，有失败项时加载失败列表。
5. 切换账号、退出或失去管理权限时中止请求并清空数据。操作超时或返回 `duplicate` 时先重查活动任务和历史记录，避免用新的操作号自动重发。

**确认框应说明**　任务按启动时的全站存量逐文件处理。取消只停止后续文件，已成功的文件保持在目标位置。迁回 MySQL 后 COS 原件保留，仍可能产生存储费用。若希望后续上传也写入目标位置，请在开始迁移前单独切换默认存储。

## 请求约定

- 完整前缀为 `/api/admin/storage/migrations`。下表用 `B` 表示该前缀。项目的 [get / post](../apps/web/src/api.ts) 会自动添加 `/api`，传给它们的路径从 `/admin/storage/migrations` 开始。
- 使用同源登录 Cookie。所有 POST 都提交 `Content-Type: application/json`，请求体最多 4096 字节，无查询参数。每次独立操作发送新的 `X-Operation-Id`，使用 `crypto.randomUUID()` 生成小写带连字符的 UUID。已有封装会自动发送操作号，并在设置账号后发送 `X-Expected-User`。
- 成功统一返回 HTTP 200 和 JSON 对象，直接读取字段。失败按 HTTP 状态与 `code` 分支。任务、账号和文件记录 ID 均为 32 位小写十六进制字符串。时间是 UTC RFC 3339 字符串，字节数和计数为整数。
- 迁移请求无需密钥、文件内容、文集 ID 或桶地址。用户不能通过此接口指定单个文集、前缀或对象。迁移不会改写正文、文档版本、分享地址和下载权限。

| 方法 | 路径              | 参数                                            | 成功响应                      |
| ---- | ----------------- | ----------------------------------------------- | ----------------------------- |
| GET  | `B/preview`       | 必传 `source`、`target`                         | 预览                          |
| POST | `B`               | `{"source":"mysql","target":"cos","version":2}` | 新任务                        |
| GET  | `B`               | 可选 `page`、`pageSize`                         | 任务分页                      |
| GET  | `B/{id}`          | 路径中的任务 ID                                 | 任务详情                      |
| POST | `B/{id}/cancel`   | `{}`                                            | 更新后的任务                  |
| GET  | `B/{id}/failures` | 可选 `page`、`pageSize`                         | 失败项分页                    |
| POST | `B/{id}/retry`    | `{"version":2}`                                 | 新任务，`retryOf` 为原任务 ID |

## 预览与存储配置

两个方向都需要已配置 COS。`GET /api/admin/storage/migrations/preview?source=mysql&target=cos` 查询 MySQL 里的存量，反向将查询参数改为 `?source=cos&target=mysql`。只允许这两组小写值，各参数传一次。

```json
{
  "source": "mysql",
  "target": "cos",
  "version": 2,
  "configured": true,
  "activeId": "",
  "assets": 12,
  "imports": 2,
  "totalFiles": 14,
  "totalBytes": 7340032
}
```

- `assets` 按文件记录统计图片及附件，覆盖历史版本、回收站和已上传但未引用的文件。同一记录被多处引用只算一次。`imports` 按原件统计导入原包或 Markdown 源文件，数据库分段合计为一个原件。`totalFiles = assets + imports`。`totalBytes` 为源文件逻辑大小，不能据此估算数据库立即释放的磁盘空间。
- `configured` 表示有与当前桶和地域匹配的凭据。预览只读数据库，不会测试实时连通性或逐一检查云文件。`activeId` 为空字符串表示当前无活动任务。运行中再次预览反映来源的当前存量，进度条应使用任务详情。
- `version` 是存储配置版本。`0` 有效，表示尚在使用环境配置。创建和重试都需要传入最新值。切勿用 `if (!version)` 拒绝零值。
- 现有 `GET /api/admin/storage` 的 `driver` 表示新上传默认位置，`source` 为配置来源 `environment` 或 `admin`。配置还包含 `version`、`bucket`、`region`、`prefix`、`credentialsSet`、`hasSessionToken` 和 `locationLocked`。请沿用现有配置表单。已保存的 COS 配置可通过 `POST /api/admin/storage/test` 测试，传 `driver: "cos"`、当前 `version`、`bucket`、`region` 和 `prefix`，省略凭据以复用已保存的值。测试会写入、读取并清理临时对象，成功返回 `{"ok":true}`。
- `configured=false` 时引导管理员配置 COS 并保存，再刷新预览。默认位置为 MySQL 且保留了 COS 凭据时，仍可双向迁移。存在活动任务时禁用存储设置保存、开始和重试。测试连接和读取设置可继续使用。

## 创建与查看任务

```http
POST /api/admin/storage/migrations
Content-Type: application/json
X-Operation-Id: 916457c1-1fa2-4c34-b1fa-39f6506c8001

{"source":"mysql","target":"cos","version":2}
```

反向提交 `{"source":"cos","target":"mysql","version":2}`。创建、重试、取消、详情和任务列表内的单条记录共用下面的结构。此例为执行结束后查询 `GET /api/admin/storage/migrations/723b59b146e44710bc8465eb807316ab` 的结果。

```json
{
  "id": "723b59b146e44710bc8465eb807316ab",
  "createdBy": "39627696f975486aac2dab665efbbe77",
  "source": "mysql",
  "target": "cos",
  "version": 2,
  "retryOf": "",
  "status": "partial",
  "assets": 12,
  "imports": 2,
  "totalFiles": 14,
  "totalBytes": 7340032,
  "succeeded": 13,
  "failed": 1,
  "remaining": 0,
  "movedBytes": 6291456,
  "createdAt": "2026-12-25T08:00:00Z",
  "updatedAt": "2026-12-25T08:00:19Z",
  "finishedAt": "2026-12-25T08:00:19Z"
}
```

- `createdBy` 为发起操作的系统管理员账号 ID。普通任务的 `retryOf` 为空字符串。`version` 固定为创建任务时的配置版本。`createdAt`、`updatedAt` 和 `finishedAt` 分别表示创建、最近进度或状态变化和结束时间，未结束时 `finishedAt` 为 `null`。
- 按文件数展示处理进度，`(succeeded + failed) / totalFiles`，分母为零时显示 0。`remaining = totalFiles - succeeded - failed`，包括正在处理的文件。`movedBytes` 只累计成功切换的字节数。处理进度达到 100% 仍须根据 `status` 判断结果。
- `GET B?page=1&pageSize=20` 按 `createdAt` 和 `id` 倒序返回 `{items: 任务数组, total: 总任务数, page: 页码, pageSize: 每页条数}`。两个分页接口均默认从第 1 页开始，每页 20 条，支持 1～100 条，只接受这两个可选参数。超出末页时 `items` 为 `[]`，保留实际 `total`。

| status       | 建议显示 | 页面行为                                 |
| ------------ | -------- | ---------------------------------------- |
| `queued`     | 排队中   | 轮询，可取消                             |
| `running`    | 迁移中   | 轮询，可取消，可查看已发生的失败         |
| `cancelling` | 正在取消 | 继续轮询，禁用重复取消                   |
| `completed`  | 全部成功 | 停止轮询                                 |
| `partial`    | 部分失败 | 停止轮询，查看失败并允许重试             |
| `failed`     | 全部失败 | 停止轮询，查看失败并允许重试             |
| `cancelled`  | 已取消   | 停止轮询，保留实际计数，区分失败和未处理 |

## 取消、失败详情与重试

- `POST B/{id}/cancel` 发送空对象 `{}`。排队中直接进入 `cancelled`。运行中先返回 `cancelling`，当前文件处理结束后停止。最后一个文件恰好处理完时以实际完成状态为准。要处理取消后剩余的文件，请重新预览并开始同方向任务，范围包括此时来源中新增加的文件。
- `GET B/{id}/failures?page=1&pageSize=20` 按类别、记录 ID 升序返回失败项。`kind=assets` 的 `recordId` 是附件 ID，`kind=imports` 的 `recordId` 是文集 ID。响应只提供脱敏原因，不包含文件名、对象键、下载地址或凭据。展示时使用 `message`，逻辑判断使用 `code`。

```json
{
  "items": [
    {
      "kind": "imports",
      "recordId": "d68da46c33304c9380e713217c5580eb",
      "sizeBytes": 1048576,
      "code": "file_integrity",
      "message": "文件大小、分段或内容校验失败，请核对原件和备份"
    }
  ],
  "total": 1,
  "page": 1,
  "pageSize": 20
}
```

| 失败项 code                | 处理建议                                   |
| -------------------------- | ------------------------------------------ |
| `source_changed`           | 来源位置或大小变化，重新预览并确认         |
| `file_integrity`           | 检查大小、原件分段、摘要及备份，修复后再试 |
| `file_storage_unavailable` | 检查 COS 凭据、权限和网络                  |
| `storage_config_changed`   | 核实目标位置及配置版本                     |
| `file_migration_failed`    | 记录任务和文件 ID，稍后重试或联系运维      |

仅当任务已结束、`failed > 0`、无其他活动任务且 COS 已配置时显示可用的「重试失败项」。按原方向重新预览后，`POST B/{id}/retry` 只传 `{"version":2}`，使用最新预览版本。后端创建独立任务，只包含原任务中失败且当前仍在来源的记录。原任务历史保留，未处理项不会进入此次重试。切换到响应的新 `id` 轮询。若失败项已被其他任务迁走，将收到 `migration_empty`。

## 接口错误

```json
{
  "code": "migration_busy",
  "message": "已有文件迁移任务在执行，请等待任务结束后再操作",
  "requestId": "5a7fd71f36094bfabc6735dd55b928ae"
}
```

| HTTP      | code                                                                                          | 页面处理                                                                       |
| --------- | --------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------ |
| 400       | `migration_direction`、`invalid_storage`、`invalid_json`、`invalid_page`、`missing_operation` | 核对方向、版本、请求体、分页和操作号                                           |
| 401       | `unauthenticated`、`session_changed`                                                          | 清空状态，重新登录                                                             |
| 403       | `forbidden`、`origin`                                                                         | 检查系统管理员身份和同源入口                                                   |
| 404       | `migration_not_found`                                                                         | 任务 ID 无效或不存在，回到列表                                                 |
| 409       | `storage_conflict`                                                                            | 重新读取配置和预览，让用户再次确认                                             |
| 409       | `migration_busy`                                                                              | 刷新预览并打开 `activeId` 对应的任务                                           |
| 409       | `migration_unconfigured`                                                                      | 引导配置并保存 COS                                                             |
| 409       | `migration_empty`                                                                             | 提示当前没有符合条件的文件，刷新预览                                           |
| 409       | `migration_state`                                                                             | 当前状态不支持取消或没有失败项，刷新详情                                       |
| 409       | `duplicate`                                                                                   | 该操作号已处理，查询任务列表和详情核实结果                                     |
| 413 / 415 | `payload_too_large`、`media_type`                                                             | 检查请求大小和 JSON 请求头                                                     |
| 500 / 503 | `internal_error`、`unavailable`、`storage_key`、`file_storage_unavailable`、`file_integrity`  | 展示提示和 `requestId`。读取可退避重试，写入先核实结果，主密钥问题交由运维排查 |

## 联调验收

使用隔离环境和测试文件。分别验证未登录、普通成员、文集管理员和系统管理员。覆盖空预览、两个方向、配置过期、重复提交、两个管理员同时操作、关闭重开、取消、部分失败、失败分页和重试。迁移前后用同一下载地址核对附件、历史版本、分享图片和导入原件。部署与备份要求见 [Docker 部署规范](docker.md#存量文件迁移)。
