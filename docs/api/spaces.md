# 页川个人空间与团队管理接口

[账号与平台管理](accounts.md)负责注册、验证会话和平台策略。新账号的个人空间与账号同一 ID，注册时不会自动加入团队。加入团队后，个人内容仍留在原空间。

## 请求与响应

- 下表省略 `/api` 前缀。请求使用同源 Cookie 和 `X-Expected-User`，受保护的 POST 另带 `X-Operation-Id`，每次新操作使用新的 UUID。重试同一次操作应保留原操作号。
- 文集、文档、导入、搜索等工作区请求使用 `X-Space-Id`。省略时仅选择本人的个人空间。每个标签页独立保存当前空间。管理接口的目标以路径中的 `:id` 为准，服务端逐项验证当前账号是否有权管理该空间。
- `POST /space-invites/preview` 可在登录前调用。其余接口均须登录。请求体为 JSON，无参数写操作发送 `{}`。成功为 HTTP 200，未标出响应的写入返回 `{}`。
- 标注“分页”的查询支持 `page`、`pageSize`、`keyword`，默认第 1 页、每页 20 条，上限 100。响应为 `{items,total,page,pageSize}`。关键词按字面匹配。搜索、重置或切换空间时从第一页查询。
- ID 均为 32 位小写十六进制字符串。时间为 UTC。表中问号表示可选。失败返回 `{code,message,requestId}`。凭据、邀请链接、密码与正文不应写入日志。

## 空间选择与设置

| 接口                          | 输入                                                                                                                           | 用途与结果                                                                                                    |
| ----------------------------- | ------------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------- |
| `GET /spaces`                 | 无                                                                                                                             | `{items,canCreateTeam,allowExternal,pending}`。个人空间固定第一项。待处理数只统计本人有效定向邀请。           |
| `POST /spaces`                | `{name,description?,icon?,defaultCreate?,allowCodes?,allowShare?,allowExport?}`                                                | `{id}`。发起人成为唯一所有者。名称去空白后 2～40 个字符，简介最多 200 字，图标最多 4 个字符。                 |
| `POST /spaces/:id/preference` | `{pinned?,isDefault?}`                                                                                                         | 仅更新本人偏好。设为默认时清除旧默认。                                                                        |
| `POST /spaces/:id/settings`   | 团队发送 `{version,name?,description?,icon?,defaultCreate?,allowCodes?,allowShare?,allowExport?}`。个人只发送 `{allowShare}`。 | 管理员可修改团队资料、持码加入和新成员创建文集默认权限。仅所有者可更改对外分享及导出策略。                    |
| `GET /spaces/:id/summary`     | 无                                                                                                                             | 个人本人或团队管理者可查 `{members,books,bytes,quota,shares,pendingBooks,imports,review}`。涵盖归档和回收站。 |

每项空间含 `id,name,code,personal,role,status,canCreate,allowShare,allowExport,pinned,isDefault,joinedAt,description,icon,defaultCreate,allowCodes,externalEnabled,restoreRequested,version`。

- `code` 是团队短编号，用于区分同名团队。个人空间没有短编号、加入日期或成员管理操作，页面应跳过对应字段。
- `role` 为 `owner`、`admin` 或 `member`。平台管理员独立于团队角色。`canCreateTeam` 控制建立新团队。每个空间的 `canCreate` 控制该空间内新建文集、导入和接收个人文集副本。普通成员默认不可创建文集，团队管理员与所有者可创建。
- `status` 为 `active`、`suspended` 或 `dissolved`。只有 `active` 可进入。停用和已解散团队只在所有者的团队列表中保留状态，供处理恢复。
- `externalEnabled` 是本地开关，`allowShare` 已结合平台策略。个人和团队对外分享默认关闭。关闭后永久撤销公开与密码链接，重新打开不会恢复。`allowExport` 默认开启。`allowCodes` 默认开启，关闭后撤销现有非定向邀请码。
- `bytes` 与 `quota` 单位为字节，`quota=0` 表示不限。用量包含文档各版本标题与正文、附件和导入原件。COS 文件取元数据大小，MySQL 文件取实际字节，同一文件只计一次。`pendingBooks` 包含负责人已停用或被移除的文集。`review` 为待审核节点数。

## 邀请与审批

| 接口                                      | 输入                             | 用途与结果                                                                                                     |
| ----------------------------------------- | -------------------------------- | -------------------------------------------------------------------------------------------------------------- |
| `POST /spaces/:id/invites`                | `{kind?,name?,days?,seats?}`     | 管理者创建，返回 `{code}`。完整邀请码只返回一次。                                                              |
| `GET /spaces/:id/invites`                 | 分页                             | 管理者查看团队邀请。按团队名称或邀请人昵称搜索。                                                               |
| `POST /spaces/:id/invites/:invite/revoke` | `{}`                             | 撤销未使用完的有效邀请。                                                                                       |
| `GET /space-invites`                      | 分页                             | 当前账号收到的定向邀请。                                                                                       |
| `POST /space-invites/preview`             | `{code}`                         | 查看有效邀请的团队名称、短编号、邀请人和到期时间。                                                             |
| `POST /space-invites/join`                | `{code,reason?}` 或 `{inviteId}` | 返回 `{id,status}`，`id` 为团队 ID。`active` 可进入，`pending` 正等待审批。只有本人的定向邀请可传 `inviteId`。 |
| `POST /space-invites/:invite/decline`     | `{}`                             | 本人拒绝定向邀请。                                                                                             |
| `GET /space-requests`                     | 分页                             | 查看本人申请。                                                                                                 |
| `POST /space-requests/:request/withdraw`  | `{}`                             | 撤回待处理申请。                                                                                               |
| `GET /spaces/:id/requests`                | 分页                             | 管理者查看申请清单。可按团队、账号或昵称搜索。                                                                 |
| `POST /spaces/:id/requests/:request`      | `{action}`                       | 管理者批准 `approve` 或拒绝 `reject`。                                                                         |

**邀请记录**含 `id,spaceId,spaceName,spaceCode,inviter,kind,expiresAt,seats,used,status,createdAt`。状态为 `pending`、`expired`、`revoked`、`full` 或 `declined`。申请记录含 `id,spaceId,spaceName,spaceCode,userId,name,nickname,reason,status,createdAt`，状态为 `pending`、`approved`、`rejected`、`expired` 或 `withdrawn`。

- `kind=review` 为默认持码申请。`seats` 默认 1 人，最多 1000 人。`reason` 最多 200 字。同一账号同一团队已有待处理申请时，重复申请不会新增记录。
- `kind=direct` 为一次直接加入。`kind=target` 为已有账号定向邀请，需传完整登录账号 `name`，且只有对应账号可接受。两种邀请均限 1 人。定向邀请的创建响应和列表不披露目标是否存在。
- `days` 可选 1、7、30，默认 7。分享链接使用 `#invite/<code>`。服务端仅保存邀请码摘要。邀请注册次数上限与成功加入人数上限各为 `seats`，独立记录。注册不会直接加入团队。定向邀请不能用于创建账号。
- 成功加入时才消耗加入名额。已在团队的成员重复提交保留原角色。被停用的成员需恢复身份。正式移除后须完成原文集交接，并通过新的定向邀请重新加入，旧角色和文集授权不会恢复。

## 成员与交接

| 接口                                   | 输入                                       | 用途与结果                                                                                                                     |
| -------------------------------------- | ------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------ |
| `GET /spaces/:id/members`              | 分页                                       | 返回 `id,name,nickname,role,status,canCreate,joinedAt,books,disabled,version`。普通成员仅能查询有效成员，隐藏负责文集数。      |
| `POST /spaces/:id/members/:uid`        | `{action,version,role?,canCreate?}`        | `update` 调整身份和普通成员创建权限，`suspend` 停用，`resume` 恢复，`remove` 正式移除。仅所有者能调整管理员。                  |
| `POST /spaces/:id/leave`               | `{}`                                       | 本人退出。团队所有者须先转让团队，文集所有者须先交接其负责的全部文集。                                                         |
| `GET /spaces/:id/assets`               | 分页，可加 `userId`                        | 管理者查看责任清单。普通成员只看本人。含 `id,ownerId,ownerName,name,archived,deleted,version,pending,shares,imports,review`。  |
| `POST /spaces/:id/transfers`           | `{kind,targetId,password?,reason?,books?}` | 返回 `{id}`，发起团队或文集交接，接收人须为另一位有效团队成员。                                                                |
| `GET /spaces/:id/transfers`            | 分页                                       | 含 `id,kind,targetId,targetName,actorId,actorName,reason,books,status,expiresAt,createdAt`。普通成员只看自己发起或接收的记录。 |
| `POST /spaces/:id/transfers/:transfer` | `{action}`                                 | 接收人确认 `accept` 或拒绝 `decline`。发起人可撤销 `cancel`。                                                                  |
| `GET /spaces/:id/audit`                | 分页，可加 `action,from,to`                | 管理者按操作者、动作与 UTC 日期范围查询，日期格式 `YYYY-MM-DD`，两端含当天。返回 `id,actorName,action,targetId,createdAt`。    |

**交接规则**

1. 团队所有者可用 `kind=owner` 加本人 `password` 转让团队。发起新转让会取消上一次未完成的所有权转让。对方确认后原所有者变成普通成员，文集负责人保持不变。
2. `kind=books` 时，`books` 传 1～100 项 `{id,version}`。普通成员只能发起自己负责的文集交接。若原负责人已失权，团队所有者须提供本人 `password` 和 1～200 字 `reason` 指定接收人。
3. 未获阅读权的标题返回空字符串，搜索也不会命中隐藏标题。交接不携带正文。接收时再次核对权限、负责人、文集版本、目录和文档快照，任何变化都会阻止整个批次。接管后原负责人不保留管理员权限。原始导入包仍受原上传者与当前所有权双重限制。
4. 交接 24 小时有效。状态为 `pending`、`accepted`、`declined`、`cancelled` 或 `expired`。停用和移除成员会取消其待处理交接并撤销其签发的邀请与分享。正式离队还会移除文集权限、指定分享名单与当前团队内的偏好和收藏。

## 生命周期与平台管理

| 接口                         | 输入                                                    | 用途与结果                                                                                                                                                        |
| ---------------------------- | ------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `POST /spaces/:id/lifecycle` | `{action,name?,password?}`                              | 所有者发送 `dissolve` 时填写完整团队名称和本人密码。发送 `restore` 申请恢复。                                                                                     |
| `GET /admin/spaces`          | 分页                                                    | 平台管理员按团队名称、短编号或所有者账号查询。含 `id,name,code,status,ownerId,ownerName,ownerDisabled,members,bytes,quota,restoreRequested,dissolvedAt,version`。 |
| `POST /admin/spaces/:id`     | `{action,version,quota?,targetId?,targetName?,reason?}` | 平台管理员执行 `suspend`、`resume`、`restore`、`quota`、`replaceOwner`。                                                                                          |

停用和解散立即停止成员访问，同时撤销旧邀请、分享及待交接任务。停用团队可由平台管理员直接恢复。已解散团队需要所有者申请，并在解散后 30 天内由平台管理员确认。期满不会自动永久删除。`replaceOwner` 只在原所有者账号被平台停用后才可执行，传入现有有效成员 `targetId` 或完整登录账号 `targetName`，并填写核验理由 `reason`。平台管理员未获文集授权时仍不能打开正文。

## 异常处理

| 错误                                         | 页面行为                                   |
| -------------------------------------------- | ------------------------------------------ |
| `401 session_changed`、`401 unauthenticated` | 清理旧账号状态，重新验证会话。             |
| `403 forbidden`                              | 刷新当前角色，收起无权执行的操作。         |
| `403 invite_mismatch`                        | 提示更换账号或联系邀请人。                 |
| `404 space_not_found`                        | 清理不可用空间缓存，回到仍可用的空间。     |
| `409 invite_unavailable`                     | 提示重新索取邀请。                         |
| `409 space_conflict`、`409 handover_changed` | 重新读取最新版本或交接清单，重新确认。     |
| `409 space_owner`、`409 space_handover`      | 先办理所有权转让或负责文集交接。           |
| `409 space_quota`                            | 当前写入已回滚，提示联系管理员设置容量。   |
| `409 duplicate`                              | 查询当前状态确认原操作结果，避免重复提交。 |

[团队真实会话冒烟脚本](../../scripts/spaces-smoke.mjs)随 `make smoke` 运行，在独立 MySQL 库中覆盖邀请、并发抢占最后名额、审批、跨权拒绝、交接状态变化、临时停用、离队、解散恢复与平台接任。
