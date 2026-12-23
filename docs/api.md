# cairn API 使用说明

> 本文件面向调用方与评审者，说明当前**已实现**接口怎么调、请求和响应长什么样、字段规则是什么。
> 接口、请求头、错误码与跨服务契约的权威来源仍是 [contracts.md](contracts.md) 与 [contracts/*.json](../contracts/)，本文件只做可读说明；二者不一致时以契约文档和机器可读 JSON 为准，并在同一变更中修正本文件。
> 示例全部为合成值，不含真实令牌、API Key、密钥或 PII。

## 1. 通用约定

| 项 | 约定 |
|---|---|
| 传输 | HTTP + JSON；仅经 Go 网关访问，默认 `127.0.0.1:8080` |
| 成功响应 | 直接返回 JSON 对象；响应体字段见各接口。列表为空时返回 `[]`，不返回 `null` |
| 错误响应 | 统一错误体，见 §1.3；不返回堆栈、SQL、驱动原文、内部地址 |
| 请求 ID | 请求头/响应头名 `X-Request-Id`；客户端可传 `^[A-Za-z0-9._-]{1,64}$`，缺失或非法时网关生成 16 位十六进制 ID；错误体 `request_id` 与响应头一致 |
| 请求体上限 | 1 MiB（`GATEWAY_HTTP_MAX_BODY_BYTES`）；超限返回 `413 PAYLOAD_TOO_LARGE` |
| JSON 解析 | 严格 JSON：拒绝未知字段、尾随数据；字段类型/必填/长度等校验失败返回 `400 INVALID_REQUEST` |
| 鉴权头 | 换票仅用 `X-API-Key`；业务接口仅用 `Authorization: Bearer <access_token>`；两者不得混用，也不得放 URL/query |
| 超时 | 网关按 `HTTP_REQUEST_TIMEOUT` 等配置约束请求；超时/上下文取消映射为 `504 UPSTREAM_TIMEOUT` 或 `499 CANCELLED` |
| 未知路径/方法 | 返回统一错误体 `404 NOT_FOUND` / `405 METHOD_NOT_ALLOWED` |

### 1.1 身份与 scope

- 业务后端先完成自身登录，再用所属 app 的命名 API Key 调 `POST /v1/auth/token` 换取平台访问令牌；API Key 只保存在业务后端，不下发到客户端。
- 平台访问令牌为短时效 HS256 JWT，claims 含 `iss=cairn`、`aud=cairn-api`、`sub=<principal_id>`、`app_id`、`scopes`、`jti`、`iat`、`exp`，header 含 `kid`；不含 participant、外部 subject 或展示资料。
- 受保护业务接口（B2 的全部 `/v1/im/*`）只接受 `Authorization: Bearer`，需要有效令牌、启用中的 app/principal/participant 与 `im` scope。服务端按令牌解析身份并写入内部传播头；外部伪造的内部头或请求体身份字段一律忽略。
- 401 与 403 语义见 §1.3；`/health`、`/ready` 不要求鉴权。

### 1.2 请求头

| 头 | 适用接口 | 说明 |
|---|---|---|
| `Authorization: Bearer <token>` | `/v1/im/*` | 平台访问令牌；缺失、非法、过期、签名/`kid` 不匹配、身份被禁用返回 401 |
| `X-API-Key: cairn_ak_<prefix>_<secret>` | `POST /v1/auth/token` | 命名 API Key；缺失、格式错误、已撤销或 app 被禁用返回 401 |
| `Content-Type: application/json` | 带请求体的 POST | JSON 请求体 |
| `X-Request-Id` | 全部 | 可选；合法值原样沿用，否则网关生成 |
| `Idempotency-Key` | `POST /v1/im/conversations/:conversation_id/messages` | 必填；1–128 个可见 ASCII 字符（`0x21–0x7e`，不含空格/控制字符）；同一请求必须重复使用同一 key；不写入日志、不明文落库 |

### 1.3 错误体与错误码

统一错误体：

```json
{
  "code": "INVALID_REQUEST",
  "message": "请求参数不合法",
  "request_id": "0123456789abcdef",
  "retryable": false,
  "details": {"fields": ["Type"]}
}
```

`details` 可选，只含安全公开信息（如校验失败字段名），不含内部细节。错误码完整表见 [contracts.md](contracts.md)「统一错误分类与错误体」与 [contracts/error-codes.json](../contracts/error-codes.json)。与当前接口相关的主要错误码：

| code | HTTP | retryable | 触发场景 |
|---|---:|---|---|
| `INVALID_REQUEST` | 400 | false | JSON/字段/查询参数/游标/`Idempotency-Key` 校验失败，公共发送 `SYSTEM` 等 |
| `UNAUTHORIZED` | 401 | false | 凭据缺失/非法/过期/撤销/禁用身份；不区分具体原因 |
| `FORBIDDEN` | 403 | false | 缺少 `im` scope、身份来源未登记、scope 越权、跨 app/冒用、禁言或策略拒绝 |
| `NOT_FOUND` | 404 | false | 未知路径；未知、归档或非成员会话（统一折叠，不泄露存在性） |
| `CONFLICT` | 409 | false | 同一 `Idempotency-Key` 对应不同请求内容 |
| `PAYLOAD_TOO_LARGE` | 413 | false | 请求体超过 1 MiB |
| `RATE_LIMITED` | 429 | true | 触发限流 |
| `CANCELLED` | 499 | false | 客户端断开或上游取消 |
| `INTERNAL_ERROR` | 500 | false | 未捕获异常/未知错误兜底 |
| `SERVICE_UNAVAILABLE` | 503 | true | 依赖未就绪、数据库不可用、优雅退出期间拒绝新请求 |
| `UPSTREAM_TIMEOUT` | 504 | true | 请求/依赖处理超时 |

## 2. 接口清单

当前仅以下路由已实现（未实现接口不在此列）：

| 方法与路径 | 鉴权 | 成功状态 | 用途 |
|---|---|---:|---|
| `GET /health` | 无 | 200 | 存活探针 |
| `GET /ready` | 无 | 200（未就绪 503） | 就绪探针：依赖与 schema 版本 |
| `POST /v1/auth/token` | `X-API-Key` | 200 | 外部身份断言换平台访问令牌（幂等） |
| `POST /v1/im/conversations` | Bearer + `im` | 201 | 创建 `GROUP`/`SUPPORT`/`BUSINESS` 会话 |
| `POST /v1/im/conversations/direct` | Bearer + `im` | 200 | 获取或创建单聊（幂等收敛到同一会话） |
| `GET /v1/im/conversations` | Bearer + `im` | 200 | 成员会话列表（keyset 分页） |
| `GET /v1/im/conversations/:conversation_id` | Bearer + `im` | 200 | 会话详情与成员 |
| `POST /v1/im/conversations/:conversation_id/messages` | Bearer + `im` | 首次 201，重放 200 | 发送消息（幂等） |
| `GET /v1/im/conversations/:conversation_id/messages` | Bearer + `im` | 200 | 会话历史消息分页 |

## 3. 探针接口

### 3.1 `GET /health`

`200 OK`：

```json
{"status": "ok", "service": "gateway", "version": "dev"}
```

不检查重依赖。

### 3.2 `GET /ready`

依赖可用且 schema 版本匹配时 `200 OK`：

```json
{"status": "ready", "service": "gateway", "version": "dev"}
```

未就绪（依赖不可用、迁移未完成或超时）返回 `503 SERVICE_UNAVAILABLE`，统一错误体，`details.status = "not_ready"`；不泄露连接串、密钥和堆栈。

## 4. 身份换票

### 4.1 `POST /v1/auth/token`

把业务后端已认证的外部身份断言为平台主体，并换取平台访问令牌。仅接受 `X-API-Key`；不接受 `Authorization` 或 query 凭据。响应带 `Cache-Control: no-store`。

请求字段：

| 字段 | 必填 | 规则 |
|---|---|---|
| `provider` | 是 | 已登记的来源平台 slug，如 `joymini` |
| `issuer` | 是 | 已登记的命名空间 slug，如 `user`/`admin`/`bot` |
| `subject` | 是 | 外部身份该命名空间内的稳定 ID（字符串） |
| `principal_type` | 是 | `HUMAN`/`BOT`/`AGENT`/`OPERATOR`/`SERVICE` |
| `scopes` | 是 | 非空字符串数组；请求 scope 必须是 API Key 允许 scope 的子集；B1/B2 仅支持 `im` |
| `profile` | 否 | 最小展示资料：`display_name`、`avatar_url` |

请求示例：

```http
POST /v1/auth/token
X-API-Key: cairn_ak_<synthetic-prefix>_<synthetic-secret>
Content-Type: application/json
X-Request-Id: example-token-001

{
  "provider": "joymini",
  "issuer": "user",
  "subject": "42",
  "principal_type": "HUMAN",
  "scopes": ["im"],
  "profile": {"display_name": "示例用户"}
}
```

成功 `200 OK`：

```json
{
  "access_token": "<opaque-bearer-token>",
  "token_type": "Bearer",
  "expires_in": 900,
  "scopes": ["im"]
}
```

说明：

- 不返回 subject、profile 或 participant。
- 同一外部身份重复换票（含同 app 的其他命名 Key）幂等复用 account/principal/participant（如含 `im` scope 则投影 participant）。
- `(provider, issuer)` 未在目标 app 的 `app_identity_sources` 登记 → `403 FORBIDDEN`；请求 scope 不是 API Key 允许子集 → `403 FORBIDDEN`；未知 scope → `400 INVALID_REQUEST`；凭据无效/撤销/禁用 → `401 UNAUTHORIZED`。
- 令牌过期后无法 refresh，用原 API Key 与同一外部身份重新换票。

## 5. IM 会话接口

全部 `/v1/im/*` 路由需要 `Authorization: Bearer <access_token>` 且令牌含 `im` scope；身份由服务端解析，请求体/请求头中的身份字段不被信任。未知、归档或非成员会话统一返回 `404 NOT_FOUND`。

### 5.1 通用响应对象

**`conversation`**

```json
{
  "id": "0195f3a0-0000-7000-8000-000000000001",
  "type": "GROUP",
  "status": "ACTIVE",
  "name": "示例群",
  "external_ref": null,
  "direct_a_participant_id": null,
  "direct_b_participant_id": null,
  "is_mute_all": false,
  "created_by_participant_id": "0195f3a0-0000-7000-8000-0000000000a1",
  "created_at": "2026-12-23T08:00:00Z",
  "updated_at": "2026-12-23T08:00:00Z"
}
```

- `type`：`DIRECT`/`GROUP`/`SUPPORT`/`BUSINESS`；`status`：`ACTIVE`/`ARCHIVED`。
- 仅 `BUSINESS` 可且必须带 `external_ref`：`{"type": "<string ≤64 字符>", "id": "<string ≤255 字符>"}`，不含订单/物流/工单等业务字段。
- 时间字段为 UTC RFC3339Nano 字符串。

**`member`**

```json
{
  "participant_id": "0195f3a0-0000-7000-8000-0000000000a1",
  "role": "OWNER",
  "muted_until": null,
  "joined_at": "2026-12-23T08:00:00Z"
}
```

`role`：`OWNER`/`ADMIN`/`MEMBER`。

**`message`**

```json
{
  "id": "0195f3a0-0000-7000-8000-000000000101",
  "conversation_id": "0195f3a0-0000-7000-8000-000000000001",
  "seq": 1,
  "sender_participant_id": "0195f3a0-0000-7000-8000-0000000000a1",
  "type": "TEXT",
  "content": "hello",
  "meta": {},
  "created_at": "2026-12-23T08:00:01Z",
  "is_self": true
}
```

- `seq` 为会话内从 1 开始单调递增、无缺口的整数；`id` 为服务端 UUIDv7。
- `sender_participant_id` 对外发送接口恒为当前发送者；`SYSTEM` 消息发送者为 `null`（仅受信内部路径产生，公共接口拒绝发送 `SYSTEM`）。
- `meta` 为规范化 JSON 对象；无 meta 时为 `{}`。

**`conversation_summary`**

```json
{
  "conversation": {"id": "0195f3a0-0000-7000-8000-000000000001", "type": "GROUP", "status": "ACTIVE", "name": "示例群", "external_ref": null, "direct_a_participant_id": null, "direct_b_participant_id": null, "is_mute_all": false, "created_by_participant_id": "0195f3a0-0000-7000-8000-0000000000a1", "created_at": "2026-12-23T08:00:00Z", "updated_at": "2026-12-23T08:00:00Z"},
  "last_seq": 1,
  "last_activity_at": "2026-12-23T08:00:01Z",
  "last_message": null
}
```

`last_message` 为最近一条 `message` 或 `null`；不提供快照、未读数或总数。

### 5.2 `POST /v1/im/conversations` — 创建会话

仅允许 `GROUP`/`SUPPORT`/`BUSINESS`；`DIRECT` 走 §5.3。

| 字段 | 必填 | 规则 |
|---|---|---|
| `type` | 是 | `GROUP`/`SUPPORT`/`BUSINESS` |
| `name` | 否 | 非空、首尾无空白、无控制字符、≤128 字符（rune） |
| `external_ref` | 仅 `BUSINESS` 必填 | `GROUP`/`SUPPORT` 传了则 400；`BUSINESS` 缺任一字段或非法则 400 |
| `member_participant_ids` | 否 | 初始成员 UUID 字符串数组；最多 50 个初始成员；成员须为同 app active participant，否则 400 |

角色规则：`GROUP` 创建者为 `OWNER`、其余成员为 `MEMBER`；`SUPPORT`/`BUSINESS` 创建者与初始成员均为 `MEMBER`。会话与初始成员、分配器行在同一事务创建；非法请求不落库。

请求示例：

```http
POST /v1/im/conversations
Authorization: Bearer <opaque-bearer-token>
Content-Type: application/json
X-Request-Id: example-conv-001

{
  "type": "GROUP",
  "name": "示例群",
  "member_participant_ids": ["0195f3a0-0000-7000-8000-0000000000b1"]
}
```

成功 `201 Created`：返回 `conversation`。

### 5.3 `POST /v1/im/conversations/direct` — 单聊 get-or-create

| 字段 | 必填 | 规则 |
|---|---|---|
| `target_participant_id` | 是 | UUID；不能是调用者自己；须为同 app active participant |

同一 app 内同一参与者对只存在一个 `ACTIVE` 单聊；重复调用或并发调用收敛到同一会话（数据库唯一约束保证），双方角色均为 `MEMBER`。成功 `200 OK`：返回 `conversation`。

### 5.4 `GET /v1/im/conversations` — 会话列表

查询参数：

| 参数 | 规则 |
|---|---|
| `limit` | 可选，默认 20，范围 1–100 |
| `before_activity_at` | 可选，RFC3339Nano 时间戳；必须与 `before_conversation_id` 成对出现 |
| `before_conversation_id` | 可选，UUID；必须与 `before_activity_at` 成对出现 |

排序：`last_activity_at DESC, conversation_id DESC`。仅返回调用者为 active 成员的 `ACTIVE` 会话。未知/重复/非法查询参数返回 400。

成功 `200 OK`：

```json
{
  "items": [
    {
      "conversation": {"id": "0195f3a0-0000-7000-8000-000000000001", "type": "GROUP", "status": "ACTIVE", "name": "示例群", "external_ref": null, "direct_a_participant_id": null, "direct_b_participant_id": null, "is_mute_all": false, "created_by_participant_id": "0195f3a0-0000-7000-8000-0000000000a1", "created_at": "2026-12-23T08:00:00Z", "updated_at": "2026-12-23T08:00:00Z"},
      "last_seq": 1,
      "last_activity_at": "2026-12-23T08:00:01Z",
      "last_message": null
    }
  ],
  "has_more": false
}
```

### 5.5 `GET /v1/im/conversations/:conversation_id` — 会话详情

路径 `conversation_id` 必须是 UUID，否则 400。仅当前 active 成员可见；非成员/未知/归档会话返回 `404 NOT_FOUND`。

成功 `200 OK`：

```json
{
  "conversation": {"id": "0195f3a0-0000-7000-8000-000000000001", "type": "GROUP", "status": "ACTIVE", "name": "示例群", "external_ref": null, "direct_a_participant_id": null, "direct_b_participant_id": null, "is_mute_all": false, "created_by_participant_id": "0195f3a0-0000-7000-8000-0000000000a1", "created_at": "2026-12-23T08:00:00Z", "updated_at": "2026-12-23T08:00:00Z"},
  "member": {"participant_id": "0195f3a0-0000-7000-8000-0000000000a1", "role": "OWNER", "muted_until": null, "joined_at": "2026-12-23T08:00:00Z"},
  "members": [
    {"participant_id": "0195f3a0-0000-7000-8000-0000000000a1", "role": "OWNER", "muted_until": null, "joined_at": "2026-12-23T08:00:00Z"},
    {"participant_id": "0195f3a0-0000-7000-8000-0000000000b1", "role": "MEMBER", "muted_until": null, "joined_at": "2026-12-23T08:00:00Z"}
  ]
}
```

`member` 是当前调用者视角的成员信息；`members` 为会话全部成员。

## 6. IM 消息接口

### 6.1 `POST /v1/im/conversations/:conversation_id/messages` — 发送消息

必须带 `Idempotency-Key` 头（1–128 个可见 ASCII 字符）；缺失或非法返回 400。路径 `conversation_id` 必须是 UUID。

请求字段：

| 字段 | 必填 | 规则 |
|---|---|---|
| `type` | 是 | 公共发送允许 `TEXT`/`IMAGE`/`AUDIO`/`VIDEO`/`FILE`/`LOCATION`；`SYSTEM` 与其他值返回 400 |
| `content` | 是 | 非空、合法 UTF-8、不含 NUL；各类型上限与限制见下表 |
| `meta` | 否 | 按类型严格校验的元数据对象；缺省为 `{}`；不接受 `null`、非对象字段或未知字段；规范化后 ≤8 KiB |

各消息类型的 `content` 与 `meta`：

| `type` | `content` | `meta` |
|---|---|---|
| `TEXT` | 文本，≤64 KiB（按字节） | 无字段（`{}`） |
| `IMAGE` | 媒体引用，≤2048 字节，无控制字符 | 必填 `width`、`height`，均为正整数 |
| `AUDIO` | 媒体引用，≤2048 字节，无控制字符 | 必填 `duration_ms`，正整数 |
| `VIDEO` | 媒体引用，≤2048 字节，无控制字符 | 必填 `width`、`height`、`duration_ms`，均为正整数 |
| `FILE` | 媒体引用，≤2048 字节，无控制字符 | 必填 `file_name`（非空、首尾无空白、无控制字符）、`size_bytes`（正整数） |
| `LOCATION` | 媒体引用/位置文本，≤2048 字节，无控制字符 | 必填 `latitude`（-90..90）、`longitude`（-180..180） |
| `SYSTEM` | 仅受信内部路径 | 公共发送拒绝 |

发送校验与事务语义：

- 调用者须为 active 成员；未知、归档、非成员会话统一 `404 NOT_FOUND`（不区分原因）。
- 个人禁言（`muted_until > now`）或全员禁言中的非 `OWNER`/`ADMIN` 成员 → `403 FORBIDDEN`；`OWNER`/`ADMIN` 在全员禁言时仍受个人禁言约束；策略拒绝 → `403 FORBIDDEN`；`muted_until` 到达边界即解除。
- 成功时消息与 `conversation_sequences` 原子递增在同一事务写入；失败/取消整体回滚，不消耗 `seq`，不留消息/事件/幂等占位。
- 幂等作用域：`app_id + principal_id + operation + Idempotency-Key` 哈希；请求哈希覆盖规范化会话、类型、内容与 `meta`。
  - 同作用域同哈希：返回首次消息，不新增消息/`seq`/幂等行；首次 `201 Created`，重放 `200 OK`。
  - 同作用域异哈希（改会话/类型/内容/`meta`）：`409 CONFLICT`，不写新消息/`seq`，原消息不变。
  - 重放判定先于禁言/策略校验；不同 `principal_id` 复用同一 key 互不影响。
  - 原始幂等键不明文落库、不进入日志。

请求示例：

```http
POST /v1/im/conversations/0195f3a0-0000-7000-8000-000000000001/messages
Authorization: Bearer <opaque-bearer-token>
Content-Type: application/json
Idempotency-Key: synthetic-key-0001
X-Request-Id: example-msg-001

{
  "type": "TEXT",
  "content": "hello"
}
```

成功（首次 `201 Created` / 重放 `200 OK`）：返回 `message`。

```json
{
  "id": "0195f3a0-0000-7000-8000-000000000101",
  "conversation_id": "0195f3a0-0000-7000-8000-000000000001",
  "seq": 1,
  "sender_participant_id": "0195f3a0-0000-7000-8000-0000000000a1",
  "type": "TEXT",
  "content": "hello",
  "meta": {},
  "created_at": "2026-12-23T08:00:01Z",
  "is_self": true
}
```

事件端口故障、DB 错误或请求取消时整个事务回滚并返回相应错误（如 `500`/`503`/`499`/`504`），后续成功发送不跳号。

### 6.2 `GET /v1/im/conversations/:conversation_id/messages` — 历史消息

仅当前 active 成员可见；非成员/未知/归档会话返回 `404 NOT_FOUND`。

查询参数：

| 参数 | 规则 |
|---|---|
| `limit` | 可选，默认 50，范围 1–100 |
| `after_seq` | 可选，正整数，排他：返回 `seq > after_seq` 的消息 |
| `before_seq` | 可选，正整数，排他：返回 `seq < before_seq` 的消息 |

`after_seq` 与 `before_seq` 互斥，同时出现返回 400。返回结果按 `seq ASC` 排序：

- 无游标：返回最新 `limit` 条；
- `after_seq`：返回比该值大的消息；
- `before_seq`：返回比该值小的消息中最近的 `limit` 条。

响应带 `has_more`，不含总数/未读数；并发追加不造成页内重复或丢失。

成功 `200 OK`：

```json
{
  "items": [
    {
      "id": "0195f3a0-0000-7000-8000-000000000101",
      "conversation_id": "0195f3a0-0000-7000-8000-000000000001",
      "seq": 1,
      "sender_participant_id": "0195f3a0-0000-7000-8000-0000000000a1",
      "type": "TEXT",
      "content": "hello",
      "meta": {},
      "created_at": "2026-12-23T08:00:01Z",
      "is_self": true
    }
  ],
  "has_more": false
}
```

## 7. 相关文档

- 契约与错误码权威：[contracts.md](contracts.md)、[contracts/error-codes.json](../contracts/error-codes.json)、[contracts/im-messaging.json](../contracts/im-messaging.json)
- B2 规格与场景：[openspec/changes/archive/2026-12-24-add-im-messaging/specs/im-messaging/spec.md](../openspec/changes/archive/2026-12-24-add-im-messaging/specs/im-messaging/spec.md)
- 身份接入与本地冒烟：[development.md](development.md)
- 测试与验收：[test-reports/2026-12-23-add-im-messaging.md](test-reports/2026-12-23-add-im-messaging.md)
