# 页川账号与平台管理接口

本轮按全新 MySQL 库初始化。个人空间直接使用用户 ID，无需单独创建。创建平台账号不会自动加入任何团队。团队管理与文集权限分别校验，平台管理员也不能直接读取他人的个人空间。

## 请求约定

- 以下路径均省略 `/api`。使用同源请求，POST 请求体为 JSON。登录凭据由服务端设置在 HttpOnly Cookie 内，前端无需接收或保存令牌。
- 已登录请求设置 `X-Expected-User` 为当前账号 ID。受保护的写操作需要 `X-Operation-Id`，值为本次操作的 UUID。重复操作号返回 `409 duplicate`，客户端先查询最新状态再决定下一步。
- 账号管理不依赖当前空间。文集、搜索、导入和导出必须带当前 `X-Space-Id`。注册完成后先读取 `GET /spaces`，默认选择返回的个人空间。
- 失败返回 `{code,message,requestId}`。遇到 `401` 清理失效会话，登录凭据错误仅在登录页显示。`403 password_required` 表示先换临时密码，其他 `403` 表示当前身份缺少权限。`429 rate_limited` 表示短时请求过多，稍后再试。
- 不在地址、日志、本地存储中写入密码、恢复码和邀请凭据。头像只支持内置选项。平台资料不包含邮箱、手机号或私人文集内容。

账号对象 `User` 包含 `id`、`name`、`nickname`、`avatar`、`admin`、`canCreate`、`disabled`、`mustChangePassword`、`personalShare`。`admin` 是平台管理员标记，`canCreate` 是个人创建团队资格。是否展示创建团队入口以 `GET /spaces` 的 `canCreateTeam` 为准。是否可在当前空间创建文集使用对应空间的 `canCreate`。`personalShare` 是个人分享偏好，实际权限还受平台策略约束。

## 初始化、登录与注册

| 接口             | 输入                                    | 成功响应与页面动作                                                                                                     |
| ---------------- | --------------------------------------- | ---------------------------------------------------------------------------------------------------------------------- |
| `GET /session`   | 无                                      | `{setup,user,registration}`。首次初始化前返回 `{setup:true,user:null}`，普通登录和注册暂不可用。未登录时 `user` 为空。 |
| `POST /setup`    | `{code,name,password,registration?}`    | 首位平台管理员 `User` 并登录。仅可初始化一次。注册方式默认 `open`。初始化码由部署人员用 `make setup-code` 在本地查看。 |
| `POST /login`    | `{name,password}`                       | `User` 并登录。`mustChangePassword=true` 时只进入改密页。                                                              |
| `POST /register` | `{name,password,nickname?,inviteCode?}` | `{user,recoveryCode}` 并登录。恢复码仅显示一次。普通账号先进入个人空间，有邀请时另行确认加入或申请。                   |
| `POST /recover`  | `{name,recoveryCode,password}`          | `{}`。传入新密码。恢复码一次性消费，所有旧会话立即失效，需要重新登录。                                                 |
| `POST /logout`   | `{}`                                    | `{}`。退出当前设备，清理当前账号本地状态。                                                                             |

账号名去除首尾空白后 1 至 64 个字符，区分大小写，不接受控制字符。昵称 1 至 32 个字符，留空沿用登录名。密码按 UTF-8 计 10 至 72 字节，不能全为空白。确认密码由页面校验，不重复传输。重复账号返回 `409 name_taken`。注册、登录和找回密码均有限频。

注册方式支持 `open` 开放个人注册、`invite` 仅凭团队邀请码注册、`closed` 仅管理员开通。邀请码从页面片段 `#invite/<code>` 或用户输入解析，调用 `POST /space-invites/preview` 传 `{code}` 核对团队名称和邀请类型。定向邀请只供目标已有账号登录。注册时服务端再次检查邀请码，每个邀请有独立的注册次数上限。注册成功后仍需调用加入接口，账号不会因邀请被撤销而删除。

## 账号中心

| 接口                     | 输入                         | 成功响应与页面动作                                                                                                                              |
| ------------------------ | ---------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| `POST /account/profile`  | `{nickname,avatar}`          | 更新后的 `User`。登录名保持不变。`avatar` 可传空字符串或内置头像编号 `portrait-01` 至 `portrait-08`。                                           |
| `POST /account/password` | `{currentPassword,password}` | 更新后的 `User`。新密码须与旧密码不同。保留当前会话，其他设备退出，旧恢复码失效。允许临时密码会话调用。                                         |
| `POST /account/recovery` | `{currentPassword}`          | `{recoveryCode}`。验证本人密码后生成一次性恢复码，旧码失效。明文仅在此次响应出现。                                                              |
| `GET /account/devices`   | 无                           | 返回当前账号有效会话数组。每项含 `id,device,current,startedAt,expiresAt`，时间为 UTC。当前设备在最前，不返回 Cookie、令牌摘要或原始浏览器标识。 |
| `POST /account/devices`  | `{id}` 或 `{others:true}`    | `{}`。退出指定其他设备或退出其他全部设备，不能影响本人当前会话或其他账号。                                                                      |

默认头像从昵称或账号名提取首个文字，无法提取时显示默认人像。旧版的八个头像按原顺序对应到新编号，登录、会话和账号列表统一返回编号或空字符串。旧客户端仍可提交原有选项，服务端保存对应编号。提交外链或其他无效值会返回 `400 invalid_avatar`。

丢失恢复码后需联系平台管理员进行线下核验。普通团队管理员不能重置全站密码。用户暂不能自助永久注销账号。

## 平台管理

| 接口                         | 输入                                                      | 结果                                                                                                                                                                    |
| ---------------------------- | --------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `GET /users`                 | `page,pageSize,keyword`                                   | `{items,total,page,pageSize}`。按账号和昵称搜索。列表中不读取个人分享开关，不用列表中的 `personalShare` 判断分享权限。                                                  |
| `POST /users`                | `{name,password,canCreate}`                               | 新建普通账号，临时密码首次登录必须更换。                                                                                                                                |
| `POST /users/:uid`           | `{canCreate}`                                             | 仅变更普通账号创建团队的资格。                                                                                                                                          |
| `POST /users/:uid/manage`    | `{action,currentPassword,password?}`                      | 操作者输入自己的管理员密码。`disable` 停用、`enable` 恢复、`reset` 重置密码、`promote` 授予平台管理权、`demote` 撤销平台管理权。重置普通账号时另传临时密码 `password`。 |
| `GET /admin/account-policy`  | 无                                                        | `{registration,allowTeams,defaultCanCreate,allowExternal,version,externalShares}`。`externalShares` 统计尚未撤销的公开和密码链接。                                      |
| `POST /admin/account-policy` | 上次读取的全部策略字段与 `version`，不含 `externalShares` | 返回新策略。过期版本返回 `409 policy_changed`，应重新读取并确认。                                                                                                       |

管理员不能停用、重置或降级自己，避免移除最后一名有效管理员。以管理员身份重置普通账号密码前须核验申请人。停用立即注销全部设备，撤销本人创建或本人负责文集的分享，终止旧访问凭据、待处理邀请和交接，保留内容及原团队身份。恢复账号后需重新登录。管理角色变化同样会使目标账号原会话失效。

`allowTeams=false` 限制仅平台管理员可创建团队。开启时对普通账号检查其 `canCreate`，`defaultCanCreate` 决定新注册用户是否默认获得资格，不改写已有授权。`allowExternal=false` 时所有空间的公开和密码分享立即撤销，放开后不自动恢复。指定成员分享仍按团队成员身份和文集权限核验。

前端使用 `apps/web/src/account/api.ts`、`apps/web/src/team/api.ts` 和统一请求层。集成场景由 `scripts/accounts-smoke.mjs` 加入 `make smoke`，依赖空库初始化、真实登录和单独的测试账号。
