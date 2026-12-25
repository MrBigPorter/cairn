# Python ↔ Go 契约

> 本文件是接口、请求头、错误码与跨服务交互的事实来源。
> 机器可读 fixture：`contracts/error-codes.json`、`contracts/sse-events.json`、`contracts/im-messaging.json`、`contracts/im-capability-policy.json`（Go 契约测试共读）。
> 全局背景与分阶段规格见 [architecture.md](architecture.md)。

原则：

- 传输：HTTP + JSON；流式统一用 SSE。
- 每次请求带 `X-Request-Id`，跨服务日志都带同一个 id；响应头/错误体回写。
- 工具 schema 就是契约：Go toolservice 按 schema 校验入参，Python 侧按 schema 生成给模型的定义。
- Go 负责连接生命周期（鉴权、超时、取消、deadline、限流）；Python 负责模型调用、控制循环与 RAG 计算。
- 对外只有 Go 网关一个入口；内部服务不直接暴露给客户端。

## 职责分工（I4 起生效，后续迭代在表里追加）

先定边界，再写实现。判断某个逻辑放哪边，按「关注点」而不是「哪个语言顺手」：

| 关注点 | 归谁 | 说明 |
|---|---|---|
| 对外连接、鉴权、限流、超时、取消传播、deadline、request id、SSE 透传 | Go 网关 | 所有外部请求只进 Go；这些是连接生命周期，不是业务 |
| 模型调用（chat / embedding / rerank）、prompt、工具循环、Agent 决策 | Python | 模型 API key 只在 Python 侧 |
| 工具 schema 定义与「要不要调工具」 | Python | 发给模型的 `tools` 由 Python 生成 |
| 工具真实执行 + 后端资源访问（通用工具数据、文件索引、幂等/审计；业务系统数据由独立业务服务或 dev/test mock 业务服务提供） | Go toolservice（I5 起） | Python 不直接连 Go 拥有的库，通过 HTTP 工具契约调用；中台核心不拥有业务数据 |
| 数据写入 | **单写者原则**：每个库/存储只有一个服务写 | toolservice/gateway/ragservice 各自独立 PostgreSQL 17 数据库与迁移目录，均由 Go 拥有写入；ragservice 同时唯一持有 Cloudflare R2 凭证；Python 只通过 Go API/契约读写，不共享连接、不直连 DB/R2 |
| 模型侧计算（切分策略、embedding 编排、引用组装） | Python | 算完的向量/候选通过契约交给数据拥有者；Python 不直连数据库 |
| 密钥与凭据 | 按用途隔离 | 模型 API key 只放 Python；数据库凭据/内部 token 只放 Go |
| 长任务、进度 SSE、重连、部署运维 | Go（I8） | Python 提供同步/流式模型步骤，Go 管任务生命周期 |

**派生规则：**

1. 对外只有一个入口：Go 网关。Python 服务与 toolservice 不直接暴露给客户端。
2. 任何跨服务调用都带 `X-Request-Id`；有会话/任务时带 `X-Session-Id`；取消/超时沿 HTTP 连接与 deadline 传播。
3. 一个存储只有一个写入者；跨服务写数据走对方暴露的契约，不共享数据库连接。
4. 工具报错在工具边界（Python 编排层或 Go toolservice）转成结构化错误，不打断 Agent 循环。
5. 后续迭代开工前，先在本表与对应 OpenSpec change 确认归属和契约，再写代码。
6. 契约变更必须同步更新 `contracts/*.json`、契约测试与 `docs/test-reports/` 对应记录。

### 各迭代落点

| 迭代 | Go | Python | 契约 |
|---|---|---|---|
| I4（契约已冻结；旧实现已删除） | SSE 网关：转发、可选鉴权、超时、取消、request id、`/health` | FastAPI 服务：工具循环、流式模型调用 | `POST /v1/chat`（SSE）、`GET /health` |
| I5 `add-tool-core` | toolservice 最小执行服务、PostgreSQL 17 工具索引、幂等/并发/限流、统一错误与日志、平台化结构 | 工具并发/超时/部分失败/重试、循环保护、统一错误与日志、分层重构 | `POST /v1/tools/{name}`、`/health`、`/ready`、统一错误体 |
| I6 `add-core-loop-closure` | PostgreSQL 17 会话/消息/审批/审计、消息状态/seq/幂等/回合锁、审批暂停恢复、trace/指标、migration 与备份恢复 | 上下文裁剪/摘要、prompt/输出校验、预算与记账、PII 脱敏、流式 heartbeat/空闲超时、评测 | 会话/消息/审批 API、SSE 扩展事件、`make eval` |
| I7 `add-minimal-rag` | PostgreSQL 17 + pgvector schema/写入、GORM 参数化 Raw SQL 向量 KNN 查询、文档/版本/向量代际基线、文档生命周期 API、`/ready` DB/schema/扩展检查 | markdown 切分、embedding 编排（默认 1024 维）、阈值/context 预算、引用组装、文档注入防护 | 文档/检索 API、Go 向量查询契约、降级规则 |
| I7.5 `add-multiformat-rag` | 多格式解析/ingestion worker、`pg_textsearch` BM25 + pgvector 混合检索/RRF/rerank、R2 资产上传代理、PostgreSQL 任务表租约、embedding 代际影子重建/切换/回退 | 文件/MIME 限制、VLM 描述、评测映射、观测与告警 | 上传 `202+job_id`/进度/图片引用、检索降级与版本状态契约 |
| I8 `add-long-task-deploy` | PostgreSQL 17 任务状态机/worker/恢复、进度 SSE 重连、全栈 compose、发布/备份/回滚 | 模型步骤幂等配合、trace 字段、日志 | 任务 API、进度 SSE 事件、部署与就绪契约 |

## 跨服务可控交互约定（I5 起强制）

### 请求上下文头

| 头 | 方向 | 规则 |
|---|---|---|
| `X-Request-Id` | 外部 → Go → Python/toolservice | 可选；缺省由 Go 生成 8 字节随机数的 16 位 hex；响应头与错误体回写；全链路日志沿用同一值 |
| `Authorization` | 客户端 → Gateway（受保护业务接口） | 业务接口只接受 `Bearer <平台访问令牌>`，并按接口所需 `scope` 授权（B1 为 `im`）；令牌由业务后端通过换票接口换取，短时效，过期后重新换票；不得放 URL/query，也不得用于换票接口 |
| `X-API-Key` | 业务后端 → Gateway（换票接口） | 仅 `POST /v1/auth/token` 使用；格式约定 `cairn_ak_<prefix>_<secret>`，服务端仅存唯一前缀与 SHA-256 哈希并恒定时间比较；同一 app 可有多把命名 key 用于轮换/撤销；不得用于业务接口或 URL/query |
| `X-Session-Id` | Gateway → Python/内部 | 有会话时携带；由服务端校验归属，客户端不能借此越权 |
| `X-Deadline` | Go → 下游 | 可选，Unix 毫秒时间戳（UTC）；下游计算剩余预算，剩 0 或过期时不再发起新工作并返回 `UPSTREAM_TIMEOUT`/`CANCELLED`；格式非法返回 `INVALID_REQUEST` |
| `X-Idempotency-Key` | 客户端/Go → toolservice、任务 API | 对工具执行/任务提交的重试必须沿用同一个 key；同一 key 重放返回同一结果且不重复产生副作用；与已有不同请求冲突返回 `CONFLICT` |
| `X-App-Id` / `X-Principal-Id` / `X-Principal-Type` / `X-Scopes` | 仅 Gateway → 内部服务 | 由可信网关鉴权后按服务端解析结果写入/覆盖；外部传入同名头必须被剥离或拒绝；内部服务不得信任外部直传 |
| `X-Request-Timeout-Ms` / 服务配置 | Gateway 入口 | 网关超时由配置与请求 deadline 共同决定，取更小者 |

- 平台身份凭据约定：`X-API-Key` 仅用于换票，`Authorization: Bearer <平台访问令牌>` 仅用于受保护业务接口，两者不得混用；换票请求携带 `provider`、`issuer`、`subject`、`principal_type`、`scopes`（B1 为 `["im"]`）与可选最小 `profile`，app 只能断言 `app_identity_sources` 登记的命名空间；受保护请求的身份由服务端从平台访问令牌验签/`kid`/时间窗并回查启用状态与 scope，业务层必须忽略请求体/自定义头伪造的身份字段；令牌只作认证凭据，数据库状态与 scope 作授权依据；换票响应设置 `Cache-Control: no-store`。

### 统一错误分类与错误体

- 错误体 JSON：`{"code":"<CODE>","message":"<脱敏文案>","request_id":"<id>","retryable":true|false,"details":{...}?}`；`details` 可选，不得包含堆栈、驱动原文、SQL、密钥或内部地址。
- 流开始前：HTTP 状态码 + JSON 错误体。
- 流开始后：HTTP 状态码已是 `200`，用 SSE `event: error`，data 为上述错误体（保留 `message` 字段，I5 起增加 `code/request_id/retryable/details`，兼容 I4 客户端）。
- 错误码单一来源：下表与 `contracts/error-codes.json` 一致，Python/Go 契约测试必须校验一致。

| code | HTTP | retryable | 用户可见 message | 典型场景 |
|---|---|---|---|---|
| `INVALID_REQUEST` | 400 | false | 请求参数不合法 | JSON/字段校验失败、工具参数 schema 不符、deadline 格式非法 |
| `UNAUTHORIZED` | 401 | false | 未通过身份验证 | 缺失/非法/过期/篡改/未知 `kid` 平台访问令牌、无效/撤销 API Key、禁用 app/principal/participant；不区分具体原因、不泄露账号是否存在 |
| `FORBIDDEN` | 403 | false | 无权执行该操作 | 合法令牌缺少接口所需 scope、app 断言未登记的身份来源命名空间、请求 scopes 非 API Key 允许子集、跨 app 或冒用 principal/participant、工具级权限不足、访问他人 session/文档；不泄露资源是否存在 |
| `NOT_FOUND` | 404 | false | 资源不存在 | 未知路径、未知工具名、不存在 session/approval/task/document |
| `METHOD_NOT_ALLOWED` | 405 | false | 请求方法不支持 | 非 POST 访问 `/v1/chat`、`/v1/tools/{name}` |
| `CONFLICT` | 409 | false | 资源状态冲突 | 幂等键冲突、session 回合锁冲突、重复审批/状态不允许 |
| `PAYLOAD_TOO_LARGE` | 413 | false | 请求体过大 | 超过请求体上限 |
| `BUDGET_EXCEEDED` | 422 | false | 超出预算或步数限制 | token/费用/工具轮数/最大轮数超限、审批过期后恢复失败等预算类终止 |
| `TOOL_FAILED` | 422 | false | 工具执行失败 | 工具逻辑执行失败（如表达式非法、资源不存在），工具层返回 |
| `RATE_LIMITED` | 429 | true | 请求过于频繁，请稍后重试 | 限流/工具并发过载 |
| `CANCELLED` | 499 | false | 请求已取消 | 客户端断开、上游取消；通常仅日志/内部映射 |
| `INTERNAL_ERROR` | 500 | false | 服务内部错误 | 未捕获异常/panic/未知错误兜底 |
| `UPSTREAM_UNAVAILABLE` | 502 | true | 上游服务暂时不可用 | Python/toolservice/模型连接失败、上游 5xx |
| `SERVICE_UNAVAILABLE` | 503 | true | 服务暂不可用 | 服务未就绪、依赖不可用、优雅退出期间拒绝新请求 |
| `UPSTREAM_TIMEOUT` | 504 | true | 上游服务响应超时 | 网关超时、模型/toolservice/DB 超时、deadline 用尽 |

> 兼容说明：I4 的 `POST /v1/chat` 非流式错误当前为 `{"error":"..."}`，SSE `error` 当前为 `{"message":"..."}`。I5 起新错误体统一为上述 envelope；`/v1/chat` 在 `/v1` 生命周期内保留 `error` 作为 `message` 的兼容别名，SSE `error` 保留 `message` 并增量增加字段；破坏性变更只能放到 `/v2`。

### 超时、取消与预算

- Go 网关使用 `context.WithTimeout(r.Context(), timeout)` 派生请求上下文；客户端断开时取消上游请求，并记录 `client disconnected` / `CANCELLED`。
- Python 收到取消或断开时取消并发工具任务、关闭上游响应、释放资源，并重新抛出 `asyncio.CancelledError`，不得吞掉或转为 `INTERNAL_ERROR`。
- Python 调 Go toolservice 使用剩余 deadline 与 `asyncio.wait_for`；Go toolservice 使用 `r.Context()` 中止 DB/HTTP 调用。
- 流式输出一旦开始（已发送首个事件）不允许重试或更换上游。
- 预算（轮数/token/费用/工具数/上下文长度）在 service 层先校验/记账；超限返回 `BUDGET_EXCEEDED` 或结构化工具错误，记录审计与 trace。

### 重试与降级

- 仅对瞬时错误（超时、连接失败、`429`、`5xx`）且未超过 deadline 时指数退避重试；`4xx` 不重试。
- 工具重试必须复用同一 `X-Idempotency-Key`；流开始后不重试。
- 单个工具失败以结构化错误结果回填给模型，不拖垮同轮其他工具或整轮对话。
- 工具服务不可用：工具调用返回结构化错误（`UPSTREAM_UNAVAILABLE`/`UPSTREAM_TIMEOUT`），Agent 可据此降级或说明；RAG 不可用：按 I7 spec 返回结构化降级/拒答并记录日志；模型不可用：返回 `UPSTREAM_*` 错误，不返回堆栈。
- 多模型 fallback、熔断、自动切换属于后置扩展。

### 日志与审计字段

- 统一结构化字段：`ts/level/service/req_id/session_id/event/upstream/status/duration_ms/error_code/attempt`（无值可省略，不写空串）。
- 统一事件名：`request_start`、`upstream_start`、`upstream_end`、`tool_start`、`tool_end`、`stream_end`、`error`；I6 可扩展 `approval_*`、`turn_*` 等，但不得改名既有事件。
- 平台身份审计事件 `identity_token_exchange`/`identity_auth_failed` 使用 `ts/level/service/req_id/event/result/app_id/api_key_id/principal_id/participant_id/principal_type/provider/issuer/scopes/error_code/duration_ms`（无值省略），不记录外部 subject、展示资料或密钥。
- IM 能力策略日志只含元数据：`request_id/app_id/principal_id/participant_id/principal_type/conversation_id/conversation_type/role/feature/policy_version/operation/result/error_code/duration_ms`（无值省略）；禁止完整 snapshot、规则列表、token、API Key、DSN、消息正文与原始幂等键。策略管理审计事件 `im_capability_policy_updated` 写入 `audit_events`，资源类型 `im_capability_policy`、资源 ID 为 `app_id`，metadata 只含 `previous_version/version/previous_snapshot_hash/snapshot_hash/changed_features`（哈希小写 hex，feature 排序），不写快照、规则、密钥或 PII。
- 禁止记录 API key、平台访问令牌、密码、token、签名、`Authorization`/`X-API-Key` 请求头、外部身份 subject、昵称/头像/展示资料/最小 profile、请求体原文、完整 prompt、完整工具参数中的敏感内容、PII、真实业务数据；工具参数仅记摘要/脱敏字段；错误日志内部可带 cause/stack，响应体绝不可带。
- 工具调用、审批决策、会话/任务状态变更写审计事件（谁、何时、对什么、结果、req_id/session_id/task_id），不记录敏感正文。
- 测试必须断言同一个 `req_id` 贯穿 Go 网关、Python、toolservice 日志，且日志/响应中不存在测试密钥与 PII 标记。

### 跨语言验证

- Python/Go 各自契约测试读取 `contracts/error-codes.json`、`contracts/sse-events.json`，校验错误码、HTTP 状态、retryable、错误体字段、SSE 事件名/必需字段一致。
- 故障注入覆盖：畸形 SSE、截断流、上游 5xx、超时、客户端断开、幂等重试、日志串联；每个阶段按正面/反面/对抗/补充四类编写 Scenario 与测试。

## `POST /v1/chat`（I4，I5 起兼容扩展）

外部只访问 Go 网关（默认 `127.0.0.1:8080`），Go 转发到 Python 服务（默认 `127.0.0.1:8000`）的同一路径。

### 请求

```http
POST /v1/chat
Content-Type: application/json
X-Request-Id: <可选；缺省由 Go 生成 8 字节随机数的 16 位 hex>

{"question": "计算 2+3*4"}
```

`question` 必填、非空字符串，否则返回 `400`。I6 起可增加可选字段（如 `session_id`、`client_msg_id`），旧客户端不传仍按无状态单轮工作。

### 响应（成功）

`200 OK`，`Content-Type: text/event-stream`。每个事件：

```
event: <name>
data: <JSON>

```

| event | data | 含义 |
|---|---|---|
| `delta` | `{"text": "..."}` | 模型文本增量，可多次 |
| `tool_call` | `{"id": "call_1", "name": "calculator", "arguments": "{\"expression\": \"2+3\"}", "result": "5"}` | 一次工具调用及其执行结果（`result` 为工具返回字符串，报错时以 `错误：` 开头） |
| `done` | `{"text": "<最终回答>", "rounds": 1}` | 流正常结束；`text` 是最后一轮完整文本，`rounds` 是模型调用轮数 |
| `error` | `{"message": "...", "code": "...", "request_id": "...", "retryable": false}` | 生成中途出错；I4 仅保证 `message`，I5 起增加统一字段；发出后关闭连接 |

I6 起增量事件（见 `contracts/sse-events.json`）：`heartbeat`（保活，客户端可忽略）、`approval_required`（审批暂停）。事件顺序：若干 `delta` / `tool_call` / 心跳/审批事件交替，最终以 `done` 或 `error` 结束（终态事件恰好一次）。

### 请求头与错误

- `X-Request-Id`：客户端可传，网关沿用；没传则网关生成。响应头回写，转发给 Python，跨服务日志都用同一个 id。
- 流开始前的错误使用普通 HTTP 状态码 + 错误体：I4 为 `{"error": "..."}`；I5 起为统一 envelope（`/v1` 兼容保留 `error` 别名）：

| 状态码 | 场景（I4 兼容） | I5 起 code |
|---|---|---|
| `400` | 请求体不是合法 JSON 或 `question` 为空 | `INVALID_REQUEST` |
| `401` | 网关配置了 `GATEWAY_API_KEY` 且 `Authorization: Bearer <key>` 不匹配 | `UNAUTHORIZED` |
| `405` | 方法不是 POST | `METHOD_NOT_ALLOWED` |
| `502` | Go 连不上 Python 服务 | `UPSTREAM_UNAVAILABLE` |
| `504` | Go 超时且尚未开始向客户端发送流 | `UPSTREAM_TIMEOUT` |

- 已经开始 SSE 之后发生的错误（模型报错、网关超时）不再改 HTTP 状态码，而是发 `event: error`，字段渐进取上表。
- 客户端断开：Go 取消上游请求，Python 停止生成并在日志记录 `client disconnected`。

## `GET /health` 与 `GET /ready`

- `GET /health`：存活探针，进程可响应即 `200 {"status":"ok","service":"<name>","version":"<version>"}`；不做重依赖检查。
- `GET /ready`（I5 起）：就绪探针，检查该服务关键依赖（gateway 检查 Python/toolservice/PostgreSQL 17 及 schema 版本，Python 检查 LLM 配置/状态客户端，toolservice 检查 PostgreSQL 17 及 schema 版本，ragservice 检查 PostgreSQL 17/schema 版本/必需扩展（`vector`、`pg_textsearch`、中文 `text_config`）/活动 embedding 模型配置一致性）；就绪 `200`，未就绪 `503` + 统一错误体/状态摘要，不泄露连接串、密钥和堆栈。
- 慢依赖检查须有超时；`/health`、`/ready` 不要求鉴权，但不得泄露内部配置细节。

## `POST /v1/tools/{name}`（I5）

Go toolservice 提供；Python `ToolClient` 调用。只允许白名单工具名，未知工具/非法参数返回统一错误体。

### 请求

```http
POST /v1/tools/{name}
Content-Type: application/json
X-Request-Id: <必填或由调用方生成；网关/toolservice 沿用>
X-Idempotency-Key: <可选；有副作用/需重试的工具必须带>
X-Deadline: <可选；Unix 毫秒>
X-Session-Id: <可选；有会话时带>
Authorization: <内部 token，按部署配置；不对外暴露 toolservice>

{"arguments": {"expression": "2+3"}}
```

- `arguments` 必须是 JSON 对象，且满足工具 schema；类型不符/缺字段/多余不允许字段返回 `400 INVALID_REQUEST`。
- 未知工具 `name` 返回 `404 NOT_FOUND`（契约测试固定此行为；工具名大小写敏感）。
- 请求体超过上限返回 `413 PAYLOAD_TOO_LARGE`；超时由 deadline/toolservice 超时共同约束，返回 `504 UPSTREAM_TIMEOUT` 或按剩余预算中止。
- 幂等：同一 `X-Idempotency-Key` 重复请求返回首次结果（响应头 `Idempotent-Replayed: true` 可辅助调试），不得重复执行副作用；同一 key 不同参数/tool 返回 `409 CONFLICT`。并发重复请求必须保证只有一个实际执行或返回冲突/同一结果（design 明确实现）。

### 响应（成功）

`200 OK`：

```json
{"tool": "calculator", "result": "5", "request_id": "<id>"}
```

- `result` 为字符串（与工具结果回填模型一致）；复杂工具可附加 `metadata`，但不得包含敏感内部信息。
- 工具逻辑失败（如表达式错误、目标资源不存在）返回 `422 TOOL_FAILED` 或 `400 INVALID_REQUEST`（参数类），统一错误体；Python 把失败转为 `错误：<message>` 工具结果回填模型，不中断 Agent 循环。
- 限流/并发过载返回 `429 RATE_LIMITED` 或 `503 SERVICE_UNAVAILABLE`（retryable=true）；客户端按重试规则退避并复用同一幂等键。
- 取消：调用方断开或 deadline 到期时，toolservice 通过 `r.Context()` 中止 DB/HTTP 操作并记录审计。

## IM 消息 API（B2）

机器可读 fixture：`contracts/im-messaging.json`（枚举、上限、分页游标、响应对象字段与错误码映射；`go/test/contract/im_messaging_test.go` 校验其与 domain 常量、handler 响应结构和统一错误体一致）。

### 通用规则

- 所有路由位于受保护 `/v1` 组，必须携带有效平台访问令牌（`Authorization: Bearer <token>`）及 `im` scope；身份由服务端解析 `app_id`/`principal_id`/`participant_id`，请求体中的身份字段不被信任。缺失或不完整身份返回 `401 UNAUTHORIZED`。
- 统一错误体见上文；IM 领域错误映射：`INVALID_REQUEST` 400、`UNAUTHORIZED` 401、`FORBIDDEN` 403、`NOT_FOUND` 404、`CONFLICT` 409、`PAYLOAD_TOO_LARGE` 413、`CANCELLED` 499、`INTERNAL_ERROR` 500、`SERVICE_UNAVAILABLE` 503、`UPSTREAM_TIMEOUT` 504。未知、归档或非成员会话统一折叠为 `404 NOT_FOUND`。
- 请求体上限 1 MiB（`GATEWAY_HTTP_MAX_BODY_BYTES`，超限 `413 PAYLOAD_TOO_LARGE`）；严格 JSON 拒绝未知字段、尾随数据与公共 `SYSTEM` 消息。
- 枚举：会话类型 `DIRECT/GROUP/SUPPORT/BUSINESS`（通用创建仅 `GROUP/SUPPORT/BUSINESS`）、会话状态 `ACTIVE/ARCHIVED`、成员角色 `OWNER/ADMIN/MEMBER`、消息类型 `TEXT/IMAGE/AUDIO/VIDEO/FILE/LOCATION/SYSTEM`（公共发送不含 `SYSTEM`）。
- 上限：初始成员 50；会话名 128 字符；外部引用 `type` 64、`id` 255；`TEXT`/`SYSTEM` 正文 64 KiB；媒体引用 2048 字节；规范化 `meta` 8 KiB；幂等键 1–128 个可见 ASCII 字符且仅经 `Idempotency-Key` 头传入（不写日志、不存明文）。

### 路由

| 方法与路径 | 成功状态 | 请求 / 查询 | 响应对象 |
|---|---|---|---|
| `POST /v1/im/conversations` | `201` | `type`、可选 `name`、`external_ref`、`member_participant_ids` | `conversation` |
| `POST /v1/im/conversations/direct` | `200` | `target_participant_id`（UUID，不能为自己） | `conversation` |
| `GET /v1/im/conversations` | `200` | `before_activity_at` + `before_conversation_id` 成对游标（可选）、`limit`（默认 20，1–100） | `conversation_list`（按 `last_activity_at DESC, conversation_id DESC`） |
| `GET /v1/im/conversations/:conversation_id` | `200` | 无 | `conversation_detail` |
| `POST /v1/im/conversations/:conversation_id/messages` | 首次 `201`，重放 `200` | `Idempotency-Key` 头；`type`、`content`、可选 `meta` | `message` |
| `GET /v1/im/conversations/:conversation_id/messages` | `200` | `after_seq` 或 `before_seq`（互斥、可选、排他）与 `limit`（默认 50，1–100） | `history_list`（按 `seq ASC`） |

### 响应对象

- `conversation`：`id/type/status/name/external_ref/direct_a_participant_id/direct_b_participant_id/is_mute_all/created_by_participant_id/created_at/updated_at`。
- `member`：`participant_id/role/muted_until/joined_at`。
- `message`：`id/conversation_id/seq/sender_participant_id/type/content/meta/created_at/is_self`。
- `conversation_summary`：`conversation/last_seq/last_activity_at/last_message`。
- `conversation_detail`：`conversation/member/members`。
- `conversation_list` 与 `history_list`：`items/has_more`（空列表返回 `[]` 而非 `null`）。
- 单聊 `POST /v1/im/conversations/direct` 幂等收敛到同一会话；消息发送同键同请求重放同一消息（`200`），同键异请求返回 `409 CONFLICT`，重放先于禁言/策略校验；失败事务不产生消息、seq、幂等或事件残留。

## IM 能力策略 API（B3）

> 状态（2026-12-26）：契约已冻结并实现；迁移 0004–0006、domain/仓储/服务核心、审计适配、handler 管理路由、网关装配与契约 fixture 均已落地，并通过单测、契约测试与真实 PostgreSQL 17 集成测试；`[人写]` 任务完成状态与归档仍待人工确认。

机器可读 fixture：`contracts/im-capability-policy.json`（feature 清单、基线默认、规则/快照上限、管理路由、授权 scope 与错误码映射；Go 契约测试校验其与 domain 常量、handler 与统一错误体一致）。

### 路由与授权

- 管理路由位于受保护 `/v1` 组，沿用 `im` scope 的平台访问令牌；此外要求服务端解析的身份 `Scopes` 含 `im_admin`（管理 API Key 使用 `["im","im_admin"]`，`identityctl issue-key`/发放服务拒绝仅 `im_admin` 而缺少 `im` 的组合，复用 B1 换票/撤销）。仅 `OPERATOR` 主体类型或普通 `im` scope 不足以授权，返回 `403 FORBIDDEN`；`app_id` 只取服务端身份上下文，不接受请求体/查询/头中的 app 参数。
- `GET /v1/im/capability-policy` → `200`：`{"version": <int64>, "schema_version": 1, "features": {...}}`。
- `PUT /v1/im/capability-policy` → `200`：请求 `{"expected_version": <int64>, "schema_version": 1, "features": {...}}`，响应同 GET 形状（返回新版本）。严格 JSON 拒绝未知字段、尾随数据、显式 `null` 与错误类型；省略 `role`/`conversation_type` 表示通配；`expected_version` 与当前版本不一致返回 `409 CONFLICT`；无变化或非法快照返回 `400 INVALID_REQUEST`；请求体超 1 MiB 返回 `413 PAYLOAD_TOO_LARGE`；策略存储/哈希校验/审计/DB 故障 fail closed 返回 `503 SERVICE_UNAVAILABLE`；取消/超时 `499 CANCELLED`/`504 UPSTREAM_TIMEOUT`；未认证 `401 UNAUTHORIZED`。错误体沿用统一信封，不暴露策略、版本或规则细节。
- 更新接口不引入 `Idempotency-Key`：`expected_version` 提供乐观并发保护；响应丢失后重试同 payload 将得到 `409`，客户端应 `GET` 当前版本后协调。

### 快照与限制

- `features` 必须恰好包含当前注册表：`im.message.send`（基线默认 `ALLOW`，主体五类全允许）、`im.conversation.create`（基线默认 `ALLOW`，主体五类全允许）、`im.voice.call`（基线默认 `DENY`，主体仅 `HUMAN`）。每个 feature 含 `default_effect`（`ALLOW/DENY`）、非空去重的 `allowed_actor_types`（`HUMAN/BOT/AGENT/OPERATOR/SERVICE`）与 `rules`；规则含可选 `role`（`OWNER/ADMIN/MEMBER`）、可选 `conversation_type`（`DIRECT/GROUP/SUPPORT/BUSINESS`）与 `effect`。同一 feature 内重复 `(role, conversation_type)` 模式拒绝。消息类型仅作为判定上下文，不是独立 feature；语音信令入口归 B7，B3 只保证策略可拒绝 `im.voice.call`。
- 上限：每 feature 规则数 20；规范化快照大小 64 KiB；请求体 1 MiB；基线版本为持久化 version 0（系统初始化，不写审计）。

## 后续接口（随阶段在对应 OpenSpec 定义后补入本文件）

- I6：会话/消息 API（session 创建/查询、消息列表/按 `seq`、取消）、审批 API（列出/批准/拒绝/过期）、转人工 API（暂停/操作员回复/取消）、trace/审计查询、`GET /metrics`。
- I7：文档 API（上传/更新/删除/重建索引/列表元数据）、检索 API（Go pgvector 查询 + Python 检索编排/引用）。
- I7.5：多格式上传返回 `202 + job_id`（Go 鉴权流式代理写 R2，异步解析/索引）、任务进度查询、引用可附图片资产引用/`page_no`/`bbox`、检索响应保留降级原因与命中分支元数据（BM25/向量/RRF/rerank），具体字段在 change specs 定义后补入。
- I8：任务 API（提交/状态/取消/重试）、进度 SSE（`progress` 事件、`Last-Event-ID` 重连）。
- 任何新增/修改接口都必须同步：本文件、`contracts/*.json`、OpenSpec specs、契约测试与文档。
