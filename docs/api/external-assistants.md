# 外部助手接入

个人连接在「账号 → 外部助手接入」创建，由页川账号持有人管理。平台管理员开启 MCP 或开放 API，团队所有者另行开启本团队并选择权限上限。新安装和升级均默认关闭。使用方式见[使用手册](../guide/07-ai.md)。

## 连接 Codex

部署在站点根目录时，对外提供同一域名的 HTTPS 入口。反向代理需保留 Host 和 Authorization，并允许最多 7 MiB 的 JSON 请求。不要记录请求体和认证头。在开发环境中可使用回环地址。代理不要把取得工作区页面的 GET 请求重写到 MCP 入口。

按页面提示在运行 Codex 的本机环境中提供临时令牌，配置示例如下。令牌只在签发时显示，服务端保存摘要。不要把令牌粘贴到对话、Git 仓库或共享项目配置。

```toml
[mcp_servers.yechuan]
url = "https://docs.example.org/mcp"
bearer_token_env_var = "YECHUAN_MCP_TOKEN"
```

使用 [Codex 的 MCP 配置](https://learn.chatgpt.com/docs/extend/mcp?surface=app) 选择实际地址。桌面客户端启动时也要能读取该环境变量。可选的 [yechuan Skill](../../integrations/codex/yechuan/SKILL.md) 总结了记录排障经验的流程，按需将整个 yechuan 文件夹放到本机的 ~/.agents/skills 目录。无需启用页川的外部模型。

## 两个入口

- MCP 使用 POST /mcp，支持 2025-11-25、2025-06-18、2025-03-26 的 Streamable HTTP JSON 响应模式。使用 initialize、notifications/initialized、ping、tools/list 和 tools/call。通知返回 202，不提供独立 GET SSE 流。工具名为下表名称加 yechuan_ 前缀，参数放在 arguments。支持的具体字段以 tools/list 返回的 schema 为准。
- 开放 API 使用 POST /api/open/v1/操作名，不加 yechuan_ 前缀。body 为同一组 JSON 参数，成功返回与工具 structuredContent 相同的对象。两个入口独立开关，共享访问范围、令牌、用量上限和操作号。
- 两者都需要 Authorization 请求头，值为 Bearer、一个空格和独立令牌。浏览器 Cookie、URL 参数、登录密码和模型 Key 均不能用于调用这些工具。访问令牌不能审批提案或修改授权。
- 客户端在工具失败时检查 isError 和 structuredContent 中的 code、message、requestId。开放 API 使用相应的 HTTP 状态及统一错误体。仅把不含敏感信息的请求标识用于诊断。

## 工具

默认使用连接的写入目标。可以传项目短名 project 匹配映射，或同时传 spaceId、bookId，必要时再传 parentId 指定目录。显式选择文集且 parentId 为空代表该文集根。无默认目标的只读连接应先取授权位置。搜索、查重和目录均按单本文集执行。目录授权只包含该目录及其后代。未授权的父级不可用。

| 操作                       | 主要参数和结果                                                                         |
| -------------------------- | -------------------------------------------------------------------------------------- |
| get_context                | 可传 project。查询账号、位置、有效权限、写作模板和智能分类偏好。此请求也是接入验证步骤 |
| list_books、list_templates | 当前连接可用的文集位置、关联的模板                                                     |
| list_tree                  | 目录和有权看到的文档标题，不读取正文                                                   |
| search、find_similar       | query。查找命中来源和匹配结果。只授权搜索时只能搜标题                                  |
| get_document、get_history  | nodeId。读取文档时可指定可见的历史 version                                             |
| upload_asset               | name 和标准 Base64 格式的 data。返回 data.assetId，有效期 15 分钟                      |
| save_record                | title、body，新建文档草稿。仅在用户明确要求另建后使用 duplicate 为 new                 |
| append_document            | nodeId、version、body，保留原文并在文末追加                                            |
| create_folder              | title，在已授权位置创建目录                                                            |
| prepare_update             | nodeId、version、title、body，提交完整修改建议                                         |
| prepare_publish            | nodeId、version，按实时审核策略生成发布或送审提案                                      |
| get_operation              | 原 operationId，核对写入回执或确认状态                                                 |

从 upload_asset 到 prepare_publish 的每项请求都需要唯一的 operationId，建议 UUID，长度 8 至 96，允许英文字母、数字、横线和下划线。网络超时先查 get_operation，重试时保留操作号和全部参数。操作号在当前连接和调用记录留存期内有效。同号不同请求返回 operation_conflict。轮换、权限变化或记录过期后无法核对时先查看页川记录及文档，避免再次创建。

新建和追加可传 assetIds。Markdown 按顺序使用 `[附件](attachment:1)` 这样的相对标识，图片使用相同编号并在链接前加感叹号。每个附件都要引用一次，最多 5 个，单文件最多 5 MiB。暂存与连接、授权版本、空间和文集绑定。草稿保存成功才正式关联，发布继续遵守原内容授权。截图和二进制文件需要用户检查敏感信息。

## 示例与确认

调用开放 API 时向 /api/open/v1/save_record 发送以下 JSON，请用新的操作号和当前项目替换示例值。

```json
{
  "operationId": "90d05762-d155-4e54-9189-ece6cf22810f",
  "project": "yechuan",
  "title": "迁移前核对数据库时区",
  "body": "## 验证方法\n\n对照迁移前后的时区和同一条记录的时间。"
}
```

- saved 表示已保存。文档默认是共享草稿，目录创建后可直接在相应目录树中看到。链接要求登录且重新检查访问范围。
- needs_choice 表示检测到相似文章。先展示候选，再由用户决定是否追加、合并、另建或取消。没有搜索权限时不返回其他文章。
- needs_confirmation 表示等待本人在页川核对，提案有效期 15 分钟。使用返回的 url，打开页面不会执行写入。已失效、其他账号、版本冲突、分享范围或审核规则发生变化时不能按原提案提交。
- submitted 是待审核快照，published 才表示已经发布。已发布版不随之后的草稿修改。跟随更新的有效分享会展示新发布版。
- 页川内部管理页面使用登录会话，GET /api/connectors 读取概览，POST 同路径管理连接及模板。平台和团队在 /api/connectors/{platform 或 team}/policy 与 grants 管理策略和分页授权。events 按 mine、team、platform 隔离。GET /api/connectors/review/{id} 读取提案，POST 同路径允许 accept 或 reject。浏览器写请求还需遵守账号绑定和操作号规则。
- 已处理的确认链接只返回 outcome 和 version。修改冲突时 latestVersion 表示用于对比的新版本，原建议只能放弃或重新发起。确认页的 assets 列出两版之间新增和移除的引用，图片预览通过 /api/connectors/review/{id}/images/{asset} 单独校验。超出空间存储额度时，新建、追加和确认写入都会回滚。
