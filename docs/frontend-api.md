# 前端页面与后端接口对照

范围以 [Gin 路由注册](../apps/api/internal/httpapi/team.go) 和 [示例入口](../apps/api/internal/httpapi/router.go) 为准。下表按模块汇总业务入口，均省略 `/api` 前缀。`GET/POST` 表示同一路径支持两种方法，花括号内每个选项代表一条路径。健康检查、静态文件和自动注册的 HEAD 不计入。表中记录的是页面调用位置，联调结果另行记录。

| 页面与入口                                   | 接口                                                                                                                                  | 数量 | 前端实现                                                                                                                       |
| -------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------- | ---: | ------------------------------------------------------------------------------------------------------------------------------ |
| 初始化、登录、退出、会话恢复                 | `GET /session`、`POST /{setup,login,logout}`                                                                                          |    4 | [应用入口](../apps/web/src/App.vue)、[登录](../apps/web/src/team/Login.vue)                                                    |
| 注册、恢复、账号中心、策略和账号管控         | 见[账号接口](api/accounts.md)                                                                                                         |   10 | [账号与安全](../apps/web/src/account/)                                                                                         |
| 个人空间、团队、邀请、成员、交接和平台治理   | 见[空间接口](api/spaces.md)                                                                                                           |   27 | [空间与团队](../apps/web/src/spaces/)                                                                                          |
| 个人文集复制到团队                           | `POST /books/:book/copy-to-space`                                                                                                     |    1 | [复制预览](../apps/web/src/spaces/CopyDialog.vue)                                                                              |
| 示例阅读、导入示例文集                       | `GET /demo`、`POST /books/example`                                                                                                    |    2 | [应用入口](../apps/web/src/App.vue)、[文集工作台](../apps/web/src/team/Books.vue)                                              |
| 平台账号、创建团队权限                       | `GET/POST /users`、`POST /users/:uid`                                                                                                 |    3 | [团队账号](../apps/web/src/team/Users.vue)                                                                                     |
| 文集工作台、文集设置、个人偏好、归档与回收站 | `GET/POST /books`、`POST /books/:book`                                                                                                |    3 | [工作台](../apps/web/src/team/Books.vue)、[文集设置](../apps/web/src/team/BookSettings.vue)                                    |
| 成员搜索、授权与移除                         | `GET/POST /books/:book/members`                                                                                                       |    2 | [文集成员](../apps/web/src/team/Members.vue)                                                                                   |
| 文件存储、测试连接                           | `GET/POST /admin/storage`、`POST /admin/storage/test`                                                                                 |    3 | [文件存储](../apps/web/src/team/StorageDialog.vue)                                                                             |
| 存量文件迁移、进度、取消与重试               | `GET/POST /admin/storage/migrations`、其下的 `GET /preview`、`GET /:id`、`GET /:id/failures`、`POST /:id/{cancel,retry}`              |    7 | [迁移面板](../apps/web/src/team/migrations/MigrationPanel.vue)、[操作与确认](../apps/web/src/team/migrations/useMigrations.ts) |
| 文档树、目录、编辑、历史、审核、发布与回收   | `GET/POST /books/:book/nodes`、`GET/POST /books/:book/nodes/:node`、`GET /books/:book/nodes/:node/history`                            |    5 | [文档工作区](../apps/web/src/library/Library.vue)、[版本历史](../apps/web/src/library/Revisions.vue)                           |
| 图片与附件                                   | `POST /books/:book/nodes/:node/assets`、`GET /books/:book/assets/:asset`                                                              |    2 | [上传](../apps/web/src/editor/assets.ts)、[正文中的授权资源链接](../apps/web/src/workspace.ts)                                 |
| 讨论、回复、解决与重新打开                   | `GET/POST /books/:book/nodes/:node/comments`、其下的 `GET /:comment`、`GET/POST /:comment/replies`、`POST /:comment/{resolve,reopen}` |    7 | [讨论面板](../apps/web/src/comments/CommentPanel.vue)、[讨论请求](../apps/web/src/comments/api.ts)                             |
| 快捷搜索、高级搜索、智能文件夹               | `GET /search`、`GET/POST /search/folders`、`POST /search/folders/:folder`                                                             |    4 | [搜索页](../apps/web/src/search/SearchPage.vue)、[智能文件夹](../apps/web/src/search/SmartFolders.vue)                         |
| 跨文集替换预览、逐篇确认                     | `POST /search/replace/{preview,apply}`                                                                                                |    2 | [批量替换](../apps/web/src/search/ReplaceDialog.vue)                                                                           |
| 分享管理、撤销与访问记录                     | `GET/POST /books/:book/shares`、`POST /books/:book/shares/:id/revoke`、`GET /books/:book/shares/:id/visits`                           |    4 | [分享管理](../apps/web/src/share/ShareManager.vue)                                                                             |
| 分享阅读、授权复核、资源与导出               | `POST /shared/{open,status,read,asset,export}`                                                                                        |    5 | [访客页](../apps/web/src/share/guest/GuestPage.vue)、[访客请求](../apps/web/src/share/guest/api.ts)                            |
| 导入预览与确认、导出、迁移报告和原件         | `POST /imports/{preview,confirm}`、`GET /books/:book/{export,import,import/source}`                                                   |    5 | [导入](../apps/web/src/transfer/ImportDialog.vue)、[导出与原件](../apps/web/src/transfer/ExportDialog.vue)                     |

## 外部助手接入

[连接管理页面](../apps/web/src/connectors/)使用登录会话。以下路径含完整前缀，`:level` 的管理范围为 `platform` 或 `team`，个人调用记录使用 `mine`。

| 页面                         | 接口                                                                                  |
| ---------------------------- | ------------------------------------------------------------------------------------- |
| 我的连接、写作规则、文档模板 | `GET/POST /api/connectors`                                                            |
| 平台与团队策略、授权管理     | `GET/POST /api/connectors/:level/policy`、`GET /api/connectors/:level/grants`         |
| 调用记录和审计               | `GET /api/connectors/:level/events`                                                   |
| 核对与确认提案               | `GET/POST /api/connectors/review/:id`、`GET /api/connectors/review/:id/images/:asset` |

外部客户端用独立令牌访问 `POST /mcp` 或 `POST /api/open/v1/:tool`。详见[授权和工具协议](api/external-assistants.md)。

## 空间与复制契约

- 文集、文档、附件、讨论、检索、替换、导入和导出请求均使用 `X-Space-Id`。缺省时进入本人的个人空间。账号登录、平台管理和团队管理路径分别按会话与目标 ID 授权。外部分享从链接定位文集和空间。
- 写入继续携带 `X-Expected-User` 与唯一 `X-Operation-Id`。切换时关闭旧预览，丢弃过期响应。工作台列表可用 `externalShares` 显示外链数量，仅向文集管理者返回未撤销且未超过有效期和访问上限的数量。
- 从个人空间发起复制，提交 `targetSpaceId`、`name` 和 `mode`。范围可选 `published` 或 `latest`。预览返回 `token`、`documents`、`attachments`、`bytes` 与 `missingLinks`。确认时原样提交三个字段和 `token`，成功返回新文集 `id`。两步要使用不同的操作号。
- 预览有效期 15 分钟，服务重启后重新预览。来源版本、目录或目标变化会返回 409。确认时复核创建权限与容量，超额或资源异常时整个副本回滚。单次复制沿用文集导出的节点数、层级和文件大小限制。

## 入口和权限

- 管理员可从工作台左下角进入「平台账号」和「文件存储」。存量迁移的列表地址为 `#admin/storage/migrations`，详情在其后追加 `/<任务 ID>`。详情页的返回按钮回到原列表。迁移只使用已保存的存储配置，详见[接口约定和验收范围](storage-migration-api.md)。
- 文集所有者和文集管理员可在「文集设置 → 成员」查询已授权成员。私有、归档文集只读。归档文集仍可按角色查看历史与回收站，恢复操作需先解除归档。
- 在目录的更多菜单中打开「目录名称历史」。恢复名称会立即生效。文档的历史恢复生成草稿，继续沿用所在文集的发布审核规则。
- 在讨论面板选择「全部历史」后，编辑成员可结合讨论范围、状态和文档版本查询。分享访客使用独立的阅读凭据，正文及资源请求绑定所选发布版本。
