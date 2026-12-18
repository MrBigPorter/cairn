# Spec Delta

## Purpose

定义跨 Python/Go 服务的运行时工程基线：环境感知配置、健康与就绪检查、统一错误模型、结构化日志、请求边界与取消、优雅退出以及容器化与自动化检查，保证后续阶段在同一基础上扩展。

## ADDED Requirements

### Requirement: 环境感知配置与启动校验

所有服务 SHALL 在启动时一次性加载强类型配置并根据 `APP_ENV`（`dev|test|staging|prod`）校验：Go 使用 Viper 局部实例（`viper.New()` + 每键显式 `BindEnv`，优先级 默认值 < 非密钥可选文件 < 本地开发 `.env` < 进程环境），Python 使用 pydantic-settings；缺失或非法配置 MUST fail-fast 退出并一次报告全部非法项；`prod` MUST 禁止 mock LLM/embedding、禁止 debug，生产密钥 MUST 只从环境变量读取；密钥不得写入镜像、日志或错误响应；业务代码 MUST 通过依赖注入获取配置，不散读环境变量。根 `.env.example` 与环境变量表 MUST 标明键名、默认值、是否必填、是否密钥。

#### Scenario: dev 默认 mock 启动成功（正面）
- **WHEN** `APP_ENV=dev` 且使用 `.env.example` 的 mock 配置启动服务
- **THEN** 服务通过配置校验并启动，`/health` 返回 200，日志不含任何密钥值

#### Scenario: prod 启用 mock 或缺失密钥（反面）
- **WHEN** `APP_ENV=prod` 且配置启用 mock LLM/embedding，或缺少必需的真实模型/数据库凭据
- **THEN** 服务启动失败并输出不含密钥的错误摘要，不进入监听状态

#### Scenario: 非法环境变量值（反面）
- **WHEN** `APP_ENV` 为未知值、端口非法、超时为负数或超时上限格式错误
- **THEN** 服务启动失败并指出变量名与校验规则（不泄露其他配置值）

### Requirement: 存活与就绪检查

各服务 SHALL 提供 `GET /health`（存活）与 `GET /ready`（就绪）：`health` 仅检查进程可响应并返回服务名与版本；`ready` MUST 在超时内检查关键依赖（网关：Python/toolservice/PostgreSQL 17 连接与 schema 版本；Python：模型配置/状态客户端；toolservice：PostgreSQL 17 连接与 schema 版本；ragservice：PostgreSQL 17、schema 版本、必需扩展（`vector`、`pg_textsearch`、中文 `text_config`）与活动 embedding 模型配置一致性），就绪返回 `200`，依赖不可用返回 `503` 且不泄露连接串、密钥或堆栈。

#### Scenario: 依赖全部可用（正面）
- **WHEN** 服务与依赖启动完成且探测在超时内完成
- **THEN** `/health` 与 `/ready` 均返回 `200`，响应包含 `status`、`service`、`version` 字段

#### Scenario: 依赖不可用（反面）
- **WHEN** Python/toolservice/PostgreSQL 任一关键依赖不可用、schema 版本不兼容或探测超时
- **THEN** `/ready` 返回 `503` 与安全的状态摘要，`/health` 仍返回 `200`（进程存活），服务记录依赖探测失败日志

#### Scenario: 未就绪时拒绝新业务请求（反面）
- **WHEN** 服务尚未完成就绪或正在优雅退出
- **THEN** 新业务请求返回 `503 SERVICE_UNAVAILABLE`（retryable=true）并带 `request_id`，不执行副作用

### Requirement: 统一错误模型与安全错误响应

Python 与 Go SHALL 使用 `docs/contracts.md` 与 `contracts/error-codes.json` 定义的错误码、HTTP 状态、`retryable` 与错误体 `{code,message,request_id,retryable,details?}`；adapter MUST 在边界翻译外部错误，service 保留错误类别，handler/中央中间件 MUST 统一映射。未捕获异常/panic MUST 兜底为 `INTERNAL_ERROR`，响应与日志 MUST NOT 泄露堆栈、驱动原文、SQL、密钥或内部地址；取消/超时 MUST 映射为 `CANCELLED`/`UPSTREAM_TIMEOUT`，不得误报内部错误。

#### Scenario: 参数错误与鉴权错误映射（正面）
- **WHEN** 请求 JSON 非法、缺少必填字段，或 Bearer token 错误
- **THEN** 分别返回 `400 INVALID_REQUEST` 与 `401 UNAUTHORIZED`，错误体含 `code/message/request_id/retryable`，`request_id` 与响应头一致

#### Scenario: 内部异常与密钥脱敏（对抗）
- **WHEN** handler/service 内部发生 panic 或抛出未捕获异常，异常信息中包含测试密钥字符串
- **THEN** 客户端只收到 `500 INTERNAL_ERROR` 安全文案，响应不含堆栈/密钥；内部日志含 `req_id` 与 cause 但同样脱敏密钥

#### Scenario: 上游超时/不可用与取消（反面）
- **WHEN** Python 调用模型超时、toolservice 连接失败，或客户端中途断开
- **THEN** 分别映射为 `UPSTREAM_TIMEOUT`/`UPSTREAM_UNAVAILABLE` 或取消语义；`asyncio.CancelledError`/`context.Canceled` 原样传播，不转为 `INTERNAL_ERROR`

#### Scenario: 流开始后的错误事件（补充）
- **WHEN** SSE 已发送首个事件后模型中途报错或网关超时
- **THEN** 不改 HTTP 状态码，发送唯一终态 `event: error`，data 含 `message` 及 `code/request_id/retryable`，随后关闭连接

#### Scenario: 跨语言错误码一致（补充）
- **WHEN** Python 与 Go 契约测试读取 `contracts/error-codes.json`
- **THEN** 两侧实现的错误码集合、HTTP 状态与 retryable 与 fixture 完全一致，无未登记错误码

### Requirement: 结构化日志与请求关联

所有服务 SHALL 输出结构化日志，统一字段 `ts/level/service/req_id/session_id/event/upstream/status/duration_ms/error_code/attempt` 与事件名 `request_start/upstream_start/upstream_end/tool_start/tool_end/stream_end/error`；`X-Request-Id` 由网关生成或沿用并透传下游、回写响应；`dev` 可输出可读格式，`staging/prod` MUST 输出 JSON；MUST NOT 记录 API key、密码、token、完整 prompt、完整敏感工具参数或 PII。

#### Scenario: 同一 req_id 贯穿跨服务日志（补充）
- **WHEN** 客户端携带 `X-Request-Id: req-demo-1` 发起一次触发工具调用的对话
- **THEN** 网关、Python 与 toolservice 日志均包含 `req_id=req-demo-1`，响应头回写同值，且可串联 `request_start` 到 `stream_end`

#### Scenario: 敏感信息不入日志（对抗）
- **WHEN** 请求包含测试 API key、密码样式的字段或 PII 标记文本，日志级别为 info/debug
- **THEN** 日志输出不包含这些敏感值，只保留脱敏字段或摘要

#### Scenario: prod JSON 日志与级别（补充）
- **WHEN** 服务以 `APP_ENV=prod` 启动
- **THEN** 日志为合法 JSON 行，包含必需字段，debug 日志关闭，不输出堆栈到客户端

### Requirement: 请求边界、超时、取消与优雅退出

服务 SHALL 强制请求体大小上限、请求/上游超时与 deadline 预算；客户端断开 MUST 取消上游请求与工具任务；收到 SIGTERM/SIGINT 时 MUST 先停止接收新请求，在超时内等待或取消在途请求，再关闭数据库/HTTP 连接池并记录退出日志；流式响应 MUST 逐事件 flush，且已开始输出后 MUST NOT 重试。

#### Scenario: 请求体超限（反面）
- **WHEN** 请求体超过配置的 `MAX_REQUEST_BYTES`
- **THEN** 服务返回 `413 PAYLOAD_TOO_LARGE`，不解析完整请求体，不泄漏内部限制信息

#### Scenario: 客户端断开取消上游（补充）
- **WHEN** 客户端在 SSE 流进行中断开连接
- **THEN** 网关 `r.Context()` 取消并关闭上游连接，Python 取消模型/工具任务，日志记录断开与取消；不再写后续事件

#### Scenario: SIGTERM 优雅退出（补充）
- **WHEN** 服务处理在途请求时收到 SIGTERM
- **THEN** 停止接受新连接（新请求 `503 SERVICE_UNAVAILABLE`），在途请求在 `SHUTDOWN_TIMEOUT` 内完成或被取消，随后关闭连接池并退出，退出日志含未完成数量

### Requirement: 分层可测试与容器运行基线

代码 SHALL 按 `handler/API → service → domain ← repository/infrastructure` 分层并支持单元测试注入替身；容器镜像 MUST 多阶段构建、非 root 运行、通过 `/health` healthcheck，`.dockerignore` MUST 排除 `.env/.git/.venv`；本地与 CI 入口 MUST 提供 `make check`（lint、test、race、e2e、架构检查、docs-check）与 `make dev/up/down`。

#### Scenario: 越层导入被检查阻断（补充）
- **WHEN** 开发者让 handler 直接导入 repository 具体实现，或让 domain 导入 infrastructure
- **THEN** 架构检查（Python import-linter/等价测试、Go internal/import 边界）失败并使 `make check` 非零退出

#### Scenario: compose 健康启动与非 root（补充）
- **WHEN** 执行 `make up` 启动最小 compose（mock/Python/Go gateway/toolservice/自定义 PostgreSQL 17）
- **THEN** 所有容器以非 root 用户运行，healthcheck 通过，`/ready` 全部就绪，mock 在 `APP_ENV=prod` 配置下被拒绝启动

#### Scenario: 镜像不含敏感文件（对抗）
- **WHEN** 检查构建产物与 `.dockerignore`
- **THEN** 镜像与构建上下文不包含 `.env`、`.git`、`.venv` 或测试密钥文件，运行时日志不含密钥

#### Scenario: make check 全链路回归（补充）
- **WHEN** 执行 `make check`
- **THEN** lint、单元测试、`go test -race ./...`、mock e2e、架构检查、docs-check 全部通过；任一失败时命令返回非零
