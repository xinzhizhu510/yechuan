# AI 写作管理接口

平台管理员开启全站服务后，个人和团队分别配置自己的模型。团队成员在工作区使用团队配置，回到个人空间使用本人的配置。缺少模型、密钥不可用或策略禁止时，服务端拒绝调用，不会尝试其他空间的服务。平台不开通、空间未配置时，普通编辑和本地 Markdown 整理仍可用。

## 页面接入顺序

1. 登录后先确定当前空间，读取[空间与团队角色](spaces.md)。平台管理员可单独查看全站策略。只有个人本人和团队所有者进入模型设置页。
2. 设置页读取 `GET /ai/settings`，显示服务地址、模型名、开关和密钥是否已设置。密钥输入框始终留空，不在浏览器持久化密钥。首次可先关闭空间开关并保存配置，连接测试通过后再打开。
3. 团队所有者可在成员列表中单独限制成员。文集所有者可在文集设置中禁止向外部模型发送该文集的内容，包括作为参考资料发送。
4. 作者进入编辑器时从 `GET /books/:book/nodes/:node/assist` 的 `service` 读取实际可用性和服务去向，不依赖管理页数据拼装权限。智能排版与其他模型操作遵守相同权限和额度。本地整理不调用模型。
5. 切换账号、空间或文集时，关闭旧配置窗口，丢弃未提交的密钥和旧的服务确认。操作失败后按响应中的 `code` 提示用户处理。

接口省略 `/api` 前缀，使用同源 Cookie 和 `X-Expected-User`。通过 `X-Space-Id` 选择空间，省略时为本人个人空间。写请求发送 JSON 和 `X-Operation-Id`，每次新操作使用新的小写 UUID，重试同一次操作保留原值。成功为 HTTP 200，失败返回 `{code,message,requestId}`。

## 平台策略

`GET /admin/ai/policy` 和 `POST /admin/ai/policy` 仅平台管理员可用，不随空间切换。默认值如下。

```json
{
  "enabled": false,
  "dailyLimit": 0,
  "monthlyLimit": 0,
  "concurrency": 4,
  "version": 1
}
```

写入至少传 `enabled` 和当前 `version`，可同时调整 `dailyLimit`、`monthlyLimit`、`concurrency`。省略的可选字段保持不变。成功响应包含最新版本。全站并发上限为 1～1000，每个账号跨空间同时最多调用一次。全站额度由所有空间共同使用，空间可设置自己的更小额度。

## 个人与团队配置

`GET /ai/settings` 与 `POST /ai/settings` 只对当前空间所有者开放，平台管理员与团队管理员身份不额外授予模型管理权。首次读取 `version=0`、`enabled=false`、`keyConfigured=false`。

**首次配置示例** 使用占位域名和测试值。实际接入须替换三项服务参数，详见[模型服务接入约束](ai-provider.md)。

```json
{
  "version": 0,
  "enabled": false,
  "endpoint": "https://api.example.com/v1",
  "model": "test-model",
  "apiKey": "sk-placeholder-for-test",
  "dailyLimit": 30,
  "monthlyLimit": 500
}
```

**成功响应示例**

```json
{
  "spaceId": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "enabled": false,
  "endpoint": "https://api.example.com/v1",
  "model": "test-model",
  "keyConfigured": true,
  "dailyLimit": 30,
  "monthlyLimit": 500,
  "version": 1,
  "platformEnabled": true
}
```

- 修改时传入 `version` 与 `enabled`，其他字段按需提交。地址不变时省略 `apiKey` 或传空字符串代表保留原密钥。更换地址、端口或路径时必须重新填写密钥。每次保存都会更新版本，即使只改变额度也需要作者重新确认。
- 暂停使用发送 `{"version":1,"enabled":false}`。删除凭据发送 `{"version":1,"enabled":false,"clearKey":true}`，同时清空地址和模型，保留已有额度和调用记录。
- `keyConfigured` 仅代表数据库中存在加密凭据。后端使用 `YECHUAN_STORAGE_KEY` 派生独立用途的加密密钥，凭据与空间、服务地址、模型和版本绑定。恢复备份时需要匹配的主密钥，丢失主密钥时可清除配置或重新提交服务密钥。

### 连接测试

`POST /ai/settings/test` 仅接收 `{"version":1}`。当前空间所有者先保存配置再测试。平台开关必须打开，空间可尚未启用。测试只发送后端预设的固定文字，不接受文档、提示词、地址或临时密钥。调用时限 10 秒，成功返回 `{"success":true,"host":"api.example.com","model":"test-model","durationMs":386}`。测试不改变配置，可能产生供应商费用。遇到断网时先核对用量，不要自动发起新的测试。

## 成员与文集开关

| GET 与 POST 路径         | 管理权限       | 作用范围                                             |
| ------------------------ | -------------- | ---------------------------------------------------- |
| `/ai/members/:uid`       | 当前团队所有者 | 限制本团队的一名有效成员，不影响其个人空间和其他团队 |
| `/books/:book/ai-policy` | 当前文集所有者 | 限制本集写作和来自本集的引用，归档文集不可修改       |

这两类接口首次读取均返回 `{"enabled":true,"version":0}`。发送 `{"enabled":false,"version":0}` 禁止使用，返回 `{"enabled":false,"version":1}`。重新允许使用仍受上级策略、空间配置、成员身份和文档权限约束。这里的版本分别属于该成员或文集的 AI 策略，与团队成员版本、文集版本互相独立。

编辑页 `service` 含 `enabled`、`host`、`model`、`revision`，关闭时还包含 `reason`。`revision` 绑定当前账号、空间、文集和各层策略版本。它只描述一次服务确认所依据的配置，不能作为写入设置的 `version`。配置或权限改变后，旧预览、生成结果和确认信息应丢弃。

## 用量和调用记录

`GET /ai/usage?scope=mine&page=1&pageSize=20` 支持每页 1～100 条，默认第 1 页、20 条，按调用开始时间倒序。

| `scope`       | 可查范围                                           |
| ------------- | -------------------------------------------------- |
| `mine` 或省略 | 当前空间内本人的记录，团队要求有效成员身份         |
| `space`       | 团队所有者、团队管理员查看当前团队，个人空间仅本人 |
| `platform`    | 仅平台管理员查看全站，不限当前空间                 |

```json
{
  "page": 1,
  "pageSize": 20,
  "total": 1,
  "today": 1,
  "month": 1,
  "unknown": 1,
  "inputTokens": 0,
  "outputTokens": 0,
  "items": [
    {
      "id": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
      "requestId": "000000000000000000000001",
      "userId": "cccccccccccccccccccccccccccccccc",
      "spaceId": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
      "action": "format",
      "model": "test-model",
      "status": "success",
      "startedAt": "2026-06-01T09:00:00Z",
      "durationMs": 1280,
      "inputTokens": null,
      "outputTokens": null
    }
  ]
}
```

- `total`、`today`、`month` 是所选范围累计、本日和本月的调用次数，按 UTC 自然日和自然月结算。平台与空间的日、月额度均可设为 0～100000000 次，0 不限。两级同时生效，额度耗尽时提示恢复时间。
- 额度在请求发出前预留，失败、取消、重试生成和连接测试同样占用调用额度。校验未通过、预览及采纳不扣额度。如果请求异常退出，最长 2 分钟后释放并发。
- `status` 为 `running`、`success`、`expired` 或具体错误码。`action=test` 表示连接测试，`format` 表示智能排版。模型未提供用量时，单条记录的两项 token 数返回 `null`，页面显示「未知」。汇总仅合计已知的 token 数，`unknown` 表示缺少统计的记录数。
- 记录不含提示词、正文、候选稿、私密链接、服务路径或密钥。账户和文集权限独立校验，查看用量不授予读取原文的权限。

## 页面错误处理

| HTTP | 错误码                                                                                                  | 处理                                                                     |
| ---- | ------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------ |
| 400  | `invalid_ai_settings`、`invalid_ai_quota`、`invalid_ai_concurrency`、`invalid_ai_scope`、`invalid_page` | 校验必填字段、限额和分页范围                                             |
| 400  | `ai_key_required`                                                                                       | 首次配置或更换服务地址时提供密钥                                         |
| 401  | `unauthenticated`、`session_changed`                                                                    | 清空敏感输入，重新登录                                                   |
| 403  | `ai_forbidden`                                                                                          | 隐藏无权管理的入口                                                       |
| 403  | `ai_disabled`、`ai_space_disabled`、`ai_member_disabled`、`ai_book_disabled`、`ai_reference_disabled`   | 区分平台、空间、成员、目标文集和来源文集限制                             |
| 404  | `space_not_found`、`member_not_found`、`book_not_found`                                                 | 刷新所在空间、成员或文集                                                 |
| 409  | `ai_policy_changed`、`duplicate`                                                                        | 刷新配置或查询调用结果，不自动重复计费操作                               |
| 429  | `ai_busy`、`ai_quota`                                                                                   | 等待当前调用结束或额度恢复，保留本地输入                                 |
| 503  | `ai_key_unavailable`                                                                                    | 检查主密钥或重新配置服务密钥，编辑页也可通过 `service.reason` 获悉此状态 |

上游鉴权、内容校验、超时和网络错误见[模型调用错误表](ai-provider.md#上游调用错误)。
