# Design

## Context

- 起点：I1–I4 旧实现、旧测试与历史文档已删除（仅保存在 git tag `i4-gateway`）；I4 契约已冻结（`POST /v1/chat`、SSE `delta/tool_call/done/error`、`X-Request-Id`），需按企业级分层从零实现并保持契约兼容。
- 目标与范围见 [proposal.md](proposal.md)；行为要求见 `specs/{tool-execution,tool-service,runtime-foundations}/spec.md`；全局规范见 [docs/architecture.md](../../../docs/architecture.md) 与 [docs/contracts.md](../../../docs/contracts.md)。
- 约束：核心最小版；Python 不直连 Go 数据；单写者；每服务独立 PostgreSQL 17 数据库与迁移目录、禁止跨服务 SQL；I4 契约兼容；不新增重型框架；每层可单测；所有文件命名遵守 `docs/standards/naming-conventions.md`；技术栈与数据库基线见 [ADR 0000](../../../docs/adr/0000-tech-stack.md) 与 [database.md](../../../docs/database.md)。

## Goals / Non-Goals

**Goals**

- 工具并发、超时、部分失败、有限重试、循环保护与不可信结果边界可运行、可测。
- Go toolservice 以分层方式实现契约、PostgreSQL 17 访问（GORM + golang-migrate；pgx 仅平台驱动/连接池细节）、幂等/并发/限流、安全边界、审计与统一错误。
- 两个服务完成分层重构与统一平台基线（配置、日志、错误、健康、退出、容器、`make check`）。
- 同步交付 I5 文档、runbook 与测试报告。

**Non-Goals**

- 不做真实业务数据库接入、MCP、插件、熔断、多模型 fallback、分布式锁/限流（后置扩展）。
- 不在 I5 持久化会话/消息/审批（I6）、不引入 pgvector/`pg_textsearch` 检索（I7/I7.5）、不做长任务队列（I8）；不接业务数据库、不做 R2/文档解析。
- 不改变 I4 功能语义与契约；不做与核心无关的 UI/管理后台。

## Decisions

### D1 分层与目录映射（I5 目标结构）

原则：`handler/API → service → domain ← repository/infrastructure`；`platform` 只放技术设施；composition root 显式装配；`README` 只保留快速入口。

**Go（模块根位于 `go/`，`go/go.mod` 声明 `module github.com/MrBigPorter/cairn/go`）**

```text
go/
  go.mod                                  # module github.com/MrBigPorter/cairn/go
  cmd/gateway/main.go                 # 入口：flags/信号/退出码；装配在 apps/gateway/app
  cmd/toolservice/main.go             # 入口：flags/信号/退出码；装配在 apps/toolservice/app
  internal/platform/
    config/config.go                  # Viper 局部实例 + BindEnv、APP_ENV 校验、强类型 Settings、fail-fast
    logging/logging.go                # slog JSON/text、字段常量、脱敏 helper
    apperror/errors.go                  # Error{Code,Message,HTTPStatus,Retryable,Cause}、构造器、Wrap、Is/As
    response/                         # 统一成功/流式响应写出
    middleware/                       # 固定顺序：recover → request-id → logging → rate-limit → timeout → body-limit → auth → handler
    database/postgres.go              # GORM 连接（内部 pgxpool）、连接池与 statement/lock/idle 超时、Ping/扩展与 schema 版本检查
    database/migrate.go               # golang-migrate + go:embed 迁移 runner（独立迁移角色）
    identifier/identifier.go clock/clock.go     # 可注入 UUIDv7/前缀 ID 与 UTC 时间
    testsupport/                         # 测试 PostgreSQL 17 容器/`TEST_DATABASE_URL`、httptest helper（仅测试）
  internal/modules/conversation/       # I5 网关代理/流式（I6 扩展为会话状态）
    handler/chat_handler.go chat_dto.go
    service/chat_service.go           # 代理/流式编排、超时、取消、错误映射、request 日志
    domain/chat.go errors.go ports.go # 领域模型/端口（AgentClient）
    client/agent_client.go            # agent 上游 HTTP/SSE 客户端
  internal/modules/tool/
    handler/tool_handler.go tool_dto.go
    service/tool_service.go           # 白名单/参数校验、幂等、并发控制、权限、通过审计端口记录、超时
    domain/tool.go errors.go ports.go # 工具定义/错误/端口（ToolExecutor、AuditRecorder、IdempotencyRepository）
    repository/
      document_repository.go idempotency_repository.go
      transaction.go mappers.go       # 事务辅助（用例层边界）、row↔domain、PostgreSQL SQLSTATE 错误翻译
    executor/
      calculator.go read_file.go http_get.go search_documents.go
    client/http_get_client.go         # 受限 http_get 客户端（SSRF 校验）
  internal/modules/audit/              # toolservice 审计域：拥有 audit_events SQL 与 mapper
    domain/                            # 审计记录值对象与审计存储端口
    repository/audit_repository.go     # audit_events 参数化写入/查询（仅本 repository 操作该表）
    adapter/audit_recorder.go          # 实现 modules/tool domain 的 AuditRecorder 端口，转发到本模块 repository
  internal/apps/gateway/{app,config,router}/    # 装配、配置、/health /ready 路由与全局中间件顺序
  internal/apps/toolservice/{app,config,router}/
  migrations/toolservice/
    0001_create_tool_tables.sql       # toolservice schema（golang-migrate + go:embed，含 down 文件）；seed 用独立脚本且仅非 prod
```

**Python（保留 `src/` layout，渐进搬迁）**

```text
python/src/cairn/
  api/
    app.py                           # create_app(settings/deps) composition root
    routers/chat_router.py health_router.py   # 仅协议解析/校验/SSE 编码
    schemas/chat_schema.py health_schema.py   # Pydantic DTO（与 domain 分离）
    middleware.py exception_handlers.py        # request id、日志、统一异常→HTTP/SSE
  services/
    chat_service.py                  # 对话用例编排：调用 loop、流式事件、预算/取消
    tool_execution_service.py        # 并发执行、超时、重试、部分失败、循环保护、不可信包装
  domain/
    message.py tool.py errors.py ports.py  # 领域模型、AppError 层级、LLMClient/ToolExecutor 等 Protocol
    agent/loop.py                    # 纯 Agent 循环/工具循环规则；不依赖 FastAPI/httpx
  infrastructure/
    config/settings.py               # pydantic-settings 环境/.env 加载与校验
    llm/openai_client.py mock_client.py  # 模型适配
    tools/local_tool_executor.py tool_service_client.py tool_registry.py
    observability/logging.py redaction.py
```

**分层落点映射（从零实现，保持冻结的 I4 契约）**

| 目标层/文件 | 说明 |
|---|---|
| `api/app.py` + `api/routers/chat_router.py` + `api/exception_handlers.py` | FastAPI 路由/SSE 编码与组合根 |
| `domain/agent/loop.py` + `services/chat_service.py` | 循环规则保持纯；流式/取消/预算编排进 service |
| `domain/tool.py` + `domain/ports.py` + `infrastructure/tools/{tool_registry,local_tool_executor,tool_service_client}.py` | 工具 schema 属 domain；执行适配进 infra |
| `infrastructure/llm/{openai_client,mock_client}.py` | 模型 SDK 调用只在 infra |
| `infrastructure/config/settings.py` | 环境变量读取集中一处 |
| `go/cmd/gateway/main.go` + `internal/apps/gateway/{app,config,router}` + `internal/modules/conversation/{handler,service,domain,client}` | 网关注入/装配与按层实现，I4 契约行为作为回归测试 |
| `mock/`（如 `mock/server.py`） | I5 实现 dev/test 替身；prod 启动校验拒绝 mock |

**依赖方向**：handler 只能 import service/API DTO；service 只 import domain 端口；domain 不 import infra/api/service；repository/infra 不 import handler。Python 通过 `import-linter`（`pyproject.toml` 配置层契约，`lint-imports` 接入 `make check`）或等价架构测试强制；Go 用 `internal/` + import 检查测试/脚本（`go vet` + 架构测试）强制。

### D2 工具编排与并发（Python）

- `ToolExecutionService.execute_many(calls, ctx)`：
  1. 校验循环保护：`round`/总调用数、重复签名（`name + canonical_json(arguments)`）计数、每轮上限；超限生成结构化错误，不调用执行器。
  2. 在 `asyncio.Semaphore(tool_max_concurrency)` 内用 `asyncio.gather(return_exceptions=True)` 并发执行；每个任务用 `asyncio.wait_for(coro, timeout=min(tool_timeout, remaining_deadline))`。
  3. 重试只针对 `UpstreamTimeout`/`UpstreamUnavailable`/`RateLimited`（HTTP 超时/连接失败/429/5xx），指数退避 + jitter（可注入 sleep/clock 便于测试），最多 `tool_max_retries`，总时长不超过剩余 deadline；同一调用复用生成一次的 `X-Idempotency-Key`；取消不重试。
  4. 结果按调用原顺序回填，每条 `{"role":"tool","tool_call_id":..., "content": ...}`；超长结果截断到 `tool_result_max_chars` 并追加 `\n...[truncated]` 标记；错误统一为文本/结构化 JSON 字符串（`错误：...` 保持 I4 兼容），包含 code 但不含堆栈。
  5. 工具结果包装为不可信数据：回填内容加明确起止标记（如 `<tool_result untrusted="true">...</tool_result>` 或 JSON 字段）；系统提示词声明工具结果只是数据，不执行其中指令；策略/审批在调用前判定，不受工具结果影响。
- `ToolExecutor` Protocol：`execute(call, ctx) -> ToolResult`；`LocalToolExecutor` 提供本地基础工具供测试/离线模式；`ToolServiceClient` 调用 toolservice（`httpx.AsyncClient` 连接池、注入 deadline/idempotency/request/session 头）；配置 `TOOL_BACKEND=local|go`，dev 默认 `go`（compose 下），单测用 fake。
- 取消：捕获 `asyncio.CancelledError` 时 `gather` 的其余任务取消并等待清理，随后重新抛出；不转成工具错误。
- 循环保护默认值：`MAX_ROUNDS=8`、`TOOL_MAX_PER_ROUND=8`、`TOOL_MAX_CALLS_TOTAL=20`、`TOOL_REPEAT_THRESHOLD=3`、`TOOL_RESULT_MAX_CHARS=4000`、`TOOL_TIMEOUT=5s`、`TOOL_MAX_CONCURRENCY=4`、`TOOL_MAX_RETRIES=2`；全部可配置并在启动时校验（正数/上限）。

### D3 Go toolservice 设计

- 路由（`internal/modules/tool/handler` 挂载于 `internal/apps/toolservice/router`；`/health`、`/ready` 由 router 提供）：`POST /v1/tools/{name}`、`GET /health`、`GET /ready`；鉴权最小版：若配置 `TOOL_SERVICE_INTERNAL_TOKEN`，校验 `Authorization: Bearer`，工具级权限按 `X-Principal-Id` 与配置的允许列表（如 `default` 允许基础工具）。
- 工具清单（白名单静态注册于 domain/service）：
  - `calculator`：仅支持数字、四则运算、括号的安全解析/evaluator（不用 `eval`），输出字符串；
  - `read_file`：从配置 `TOOL_SERVICE_DOCS_ROOT` 读取合成文档；`filepath.Clean` + `EvalSymlinks`/前缀校验，拒绝 `..`、绝对路径与逃逸；
  - `http_get`：仅允许 `TOOL_SERVICE_HTTP_ALLOWLIST` 主机、`http/https`；解析并拒绝回环/私网/链路本地/未指定/云元数据地址（用 `net.IP` 判定 + 自定义 `DialContext` 二次校验防 DNS rebinding）；超时/响应大小上限；
  - `search_docs`：查询 PostgreSQL `documents`（参数化 `ILIKE` 或 `to_tsvector` 词法最小版；I5 不声称 BM25），返回脱敏片段；演示 repository/PostgreSQL/索引。
- 输入校验：每个工具在 domain 定义 schema（必填/类型/额外字段）；handler 只解析 JSON 与提取上下文，service 调 domain 校验；不允许 `map[string]any` 直接进 SQL。
- PostgreSQL schema（`go/migrations/toolservice/0001_create_tool_tables.sql`，golang-migrate 维护 `schema_migrations`；运行在独立数据库 `cairn_toolservice`，迁移角色与运行时角色分离；其中 `audit_events` 表归 `modules/audit` 所有）：
  - `documents(document_id UUID PRIMARY KEY, tenant_id TEXT NOT NULL, title TEXT NOT NULL, content TEXT NOT NULL, content_hash TEXT NOT NULL, updated_at TIMESTAMPTZ NOT NULL)`
  - `idempotency_keys(key TEXT NOT NULL, tool_name TEXT NOT NULL, tenant_id TEXT NOT NULL, request_hash TEXT NOT NULL, status_code INTEGER NOT NULL, response_body JSONB NOT NULL, created_at TIMESTAMPTZ NOT NULL, expires_at TIMESTAMPTZ NOT NULL, PRIMARY KEY(tenant_id, tool_name, key))`
  - `audit_events(audit_event_id UUID PRIMARY KEY DEFAULT gen_random_uuid(), tenant_id TEXT NOT NULL, req_id TEXT NOT NULL, session_id TEXT, principal_id TEXT, tool_name TEXT NOT NULL, status TEXT NOT NULL, error_code TEXT, duration_ms INTEGER NOT NULL, args_digest TEXT, created_at TIMESTAMPTZ NOT NULL)`
  - 索引：`uq_documents_tenant_hash(tenant_id, content_hash)`、`idx_audit_events_tenant_created(tenant_id, created_at DESC)`、`idx_audit_events_req_id(req_id)`、`idx_idempotency_keys_expires(expires_at)`。ID 由应用生成 UUIDv7/前缀 ID，时间统一 UTC `TIMESTAMPTZ`。
- 幂等流程：service 先按 `(tenant_id, tool_name, key)` 计算 `request_hash` 查表；存在且 hash 相同→返回缓存状态/响应并加 `Idempotent-Replayed: true`；hash 不同→`409 CONFLICT`；不存在→短事务插入占位行（`status_code=0`、唯一约束防并发重复；冲突时回读并按上述规则处理），事务外执行工具后更新结果；崩溃留下的占位在 `expires_at` 过期后可被重试接管（`FOR UPDATE SKIP LOCKED`/条件更新）。校验工具参数后再占用幂等键；参数校验失败不占键；不把长执行包在数据库事务里。常规 CRUD 用 GORM v2 模型，条件抢占/清理用同一 GORM 事务内参数化 Raw/Exec。
- 并发/限流：`golang.org/x/sync/semaphore` 限制同时在途工具数；`golang.org/x/time/rate` 做令牌桶限流；超限立即 `429 RATE_LIMITED`（retryable=true）或 `503 SERVICE_UNAVAILABLE`（队列满），不无界排队。
- 错误翻译：handler 解析失败（含未知字段被 `DisallowUnknownFields` 拒绝）→`INVALID_REQUEST`；未知工具/工具不存在→`NOT_FOUND`；工具执行逻辑失败→`TOOL_FAILED`；GORM `ErrRecordNotFound`→`NOT_FOUND`；唯一冲突 SQLSTATE `23505`→`CONFLICT`；外键冲突→校验/冲突；序列化失败 `40001`/死锁 `40P01` 回滚后有界重试，仍失败→`SERVICE_UNAVAILABLE`；DB 不可用/连接池耗尽→`SERVICE_UNAVAILABLE`/`UPSTREAM_UNAVAILABLE`；`context.DeadlineExceeded`→`UPSTREAM_TIMEOUT`；`context.Canceled`→`CANCELLED`；其余→`INTERNAL_ERROR`（日志留 cause，不含 SQL 参数）。
- 审计：service 在调用前后通过自身 domain 的 `AuditRecorder` 端口记录耗时/状态/错误码/参数摘要（SHA-256 截断或字段级脱敏）；`modules/audit/adapter` 实现该端口并经 `modules/audit/repository` 写 `audit_events`（tool 模块不 import audit service/handler、不自写审计 SQL）；写失败记 ERROR 日志，不影响工具结果。日志字段遵守 contracts。

### D4 网关与 Python 运行时基础

- 共享平台：
  - Go `internal/platform/apperror` 错误类型与构造器；`Error()` 返回安全 message，`Unwrap()` 保留 cause；`WriteHTTP(w, r, err)` 输出 envelope 并从 context 取 `request_id`；SSE 错误事件复用同一结构。
  - Python `domain/errors.py` AppError 层级；`api/exception_handlers.py` 注册 FastAPI exception handlers；流内错误由 SSE 生成器捕获 `AppError` 发送 `event:error`，未知异常转 `INTERNAL_ERROR`，`CancelledError` 直接重抛。
- 中间件顺序（Go）：`recover → request-id → logging → rate-limit → timeout → body-limit → auth → handler`；Python 用 middleware + dependencies 实现同序；`/health`、`/ready` 跳过重 body/auth（不泄露）。JSON 解码拒绝未知字段（`DisallowUnknownFields`），统一响应单一写入口。
- `X-Deadline`：解析 Unix 毫秒；非法→`INVALID_REQUEST`；已过期→`UPSTREAM_TIMEOUT`/`CANCELLED` 取决场景；Go 把 deadline 作为 `context.WithDeadline` 上限与 `GATEWAY_TIMEOUT` 取更小；Python 透传给 toolservice 并计算剩余时间。
- 日志：Go `log/slog`（dev `TextHandler`，prod JSON），Python `logging` JSON formatter/可读 formatter；字段常量在 platform/observability；新增 `redaction` helper（对 key/token/password/PII 模式脱敏）；`req_id` 在 context/RequestContext 中传递；不允许直接记录请求体全文。
- 优雅退出：Go `signal.NotifyContext` + `http.Server.Shutdown(ctx)` + 关闭 DB/client；Python uvicorn shutdown 时取消流生成器/关闭 `httpx.AsyncClient`；退出日志记录在途数量与超时。
- 配置与 `.env`：根 `.env.example` 与 `docs/environment.md`（I5 落地）列出全部变量（键名、默认值、是否必填、是否密钥）；Python 用 pydantic-settings 统一读取环境/本地 `.env`（不再单独使用 `python-dotenv`）；Go 用 Viper 局部实例 `viper.New()` + 每个键显式 `BindEnv` + mapstructure `Unmarshal` 到强类型结构并逐项校验，优先级为默认值 < 非密钥可选文件 < 本地开发 `.env` < 进程环境，生产密钥只从环境变量读取；`APP_ENV=prod` 时 `LLM_MODE=mock`/`EMBEDDING_MODE=mock`/`TOOL_BACKEND=local` 拒绝启动；`debug` 默认 false；`LOG_FORMAT` 由 `APP_ENV` 决定且可显式覆盖但 prod 强制 JSON。
- 关键变量（I5）：通用 `APP_ENV`、`SERVICE_NAME`、`VERSION`、`LOG_LEVEL`、`INTERNAL_TOKEN`(secret)；gateway：`GATEWAY_HTTP_ADDR`、`GATEWAY_DATABASE_URL`(secret)、`GATEWAY_API_KEY`(secret)、`AGENT_BASE_URL`、`TOOL_SERVICE_BASE_URL`、`GATEWAY_TIMEOUT`、`MAX_REQUEST_BYTES`、`SHUTDOWN_TIMEOUT`、`READY_TIMEOUT`；Python：`LLM_MODE=openai|mock`、`LLM_BASE_URL`、`LLM_API_KEY`(secret，旧项目前缀变量/`DEEPSEEK_API_KEY` 不再使用)、`LLM_MODEL`、`TOOL_BACKEND=go|local`、`TOOL_TIMEOUT`、`TOOL_MAX_CONCURRENCY`、`TOOL_MAX_PER_ROUND`、`TOOL_MAX_CALLS_TOTAL`、`TOOL_REPEAT_THRESHOLD`、`TOOL_RESULT_MAX_CHARS`、`TOOL_MAX_RETRIES`、`MAX_ROUNDS`；toolservice：`TOOL_SERVICE_HTTP_ADDR`、`TOOL_SERVICE_DATABASE_URL`(secret)、`TOOL_SERVICE_INTERNAL_TOKEN`(secret)、`TOOL_SERVICE_DOCS_ROOT`、`TOOL_SERVICE_HTTP_ALLOWLIST`、`TOOL_SERVICE_MAX_CONCURRENCY`、`TOOL_SERVICE_RATE_LIMIT_RPS`、`TOOL_SERVICE_IDEMPOTENCY_TTL`、`TOOL_SERVICE_ALLOWED_TOOLS`、`TOOL_SERVICE_PRINCIPAL_TOOLS`；PostgreSQL：`POSTGRES_*`、`TEST_DATABASE_URL`。最终变量表在 `docs/environment.md` 权威维护，I5 实现后回填并同步根 `.env.example` 与 `python/.env.example`。

### D5 容器与自动化

- `deploy/docker/agent.Dockerfile`：多阶段（builder 用 uv 安装依赖/拷贝源码 → runtime 非 root 用户、仅拷贝 venv/源码、`EXPOSE`、`CMD uvicorn`；基础镜像固定 `python:3.12-slim` tag/digest）；`gateway.Dockerfile` / `toolservice.Dockerfile`：多阶段 Go build（`CGO_ENABLED=0`，`go.mod`/`go.sum` 锁定依赖，多阶段 non-root distroless/alpine 运行时，静态二进制健康检查）；`deploy/docker/postgres.Dockerfile`：基于 PostgreSQL 17 固定 tag/digest，安装锁定版本的 pgvector、`pg_textsearch`（`shared_preload_libraries='pg_textsearch'`）与中文分词扩展（I7/I7.5 验证并固化），供 compose 与 testcontainers 同源使用。
- `.dockerignore` 排除 `.env`、`.git`、`.venv`、`__pycache__`、测试缓存、docs 中敏感文件；compose 最小服务：mock、agent、toolservice、gateway、自定义 PostgreSQL 17（`cairn_gateway`/`cairn_toolservice` 库由初始化脚本创建），healthcheck 用 `/health`/`/ready`，PostgreSQL 数据卷持久化，依赖 `depends_on` + healthcheck；迁移在服务启动前由独立命令/初始化步骤执行。
- `Makefile`：`sync`、`test`、`lint`、`fmt`、`mock`、`serve-agent`、`serve-gateway`、`serve-toolservice`、`dev`、`up`、`down`、`e2e`、`check`、`docs-check`、`test-db`（真实 PostgreSQL 17 测试入口，强制 `TEST_DATABASE_URL` 或 testcontainers/Docker，缺失即失败）、`test-rag`/`eval`（后置阶段占位说明）；`make check = lint + architecture-check + test + go test -race ./... + e2e + docs-check`（mock 模式）。`make docs-check` 用轻量脚本校验相对链接、必需章节/fixture JSON/报告规范，后续阶段扩展。

### D6 错误翻译点与日志脱敏表

| 层/边界 | 输入错误 | 输出错误 | 日志 |
|---|---|---|---|
| toolservice handler | JSON/参数/路由失败 | 400/404/405/413/415?（按 `contracts/error-codes.json`） | `request_start`/`error`，不记原始敏感参数 |
| toolservice service | 工具逻辑失败、限流、幂等冲突、超时 | `TOOL_FAILED`/`RATE_LIMITED`/`CONFLICT`/`UPSTREAM_TIMEOUT`/`SERVICE_UNAVAILABLE` | `tool_start`/`tool_end` + audit，参数摘要 |
| toolservice repository | `gorm.ErrRecordNotFound`/`23505`/`40001`/`40P01`/连接失败 | `NOT_FOUND`/`CONFLICT`/`SERVICE_UNAVAILABLE`/`UPSTREAM_UNAVAILABLE` | `error` 含操作名/SQLSTATE/cause（内部，不含 SQL 参数） |
| Python tool client | httpx timeout/connect/status | `UPSTREAM_TIMEOUT`/`UPSTREAM_UNAVAILABLE`/`TOOL_FAILED`/`INVALID_REQUEST` | `tool_end`/`error` |
| Python agent/service | LLM 错误/预算/输出畸形 | `UPSTREAM_*`/`BUDGET_EXCEEDED`/`INTERNAL_ERROR` | `upstream_*`/`stream_end`/`error`；不记 prompt 全文 |
| Go gateway | 上游连不上/超时/取消/panic | 502/504/取消/`INTERNAL_ERROR` | `upstream_*`/`stream_end`/`error`，响应脱敏 |

### D7 环境行为与生产安全闸门（I5）

- `dev/test`：mock LLM/embedding 允许，可读日志，本地 PostgreSQL 17 容器/临时测试库，compose 非 root 也生效；`staging`：prod-like，禁用 debug，JSON 日志，独立合成数据，允许沙箱外部服务；`prod`：禁止 mock、缺配置 fail-fast、JSON 日志、错误脱敏、非 root、`.dockerignore`、CORS 白名单、SSE 代理 `X-Accel-Buffering: no`/关闭缓冲、`/ready`（DB/schema 版本/扩展）通过才接流。
- 启动自检/测试覆盖 prod 闸门：`APP_ENV=prod` + mock 配置必须启动失败；日志/响应扫描无测试密钥与 PII 标记；镜像检查不含 `.env`。
- I5 起所有服务使用 PostgreSQL 17（每服务独立数据库/迁移目录/角色，禁止跨服务 SQL）；迁移用 golang-migrate + embed，只做向前追加与 expand-contract，启动前校验 schema 版本与必需扩展；备份恢复用与服务器主版本匹配的 `pg_dump`/`pg_restore`，备份脚本与 runbook 在 I5 提供基础版本；索引/观测/回退细则以 [database.md](../../../docs/database.md) 为准。

## Risks / Trade-offs

- [从零实现可能偏离 I4 契约] → 先按 I4 契约写契约/回归测试，再逐层实现，每步 `make check`；I4 契约作为固定测试。
- [PostgreSQL 自定义镜像/扩展构建与版本漂移] → 固定基础镜像与扩展版本/digest；compose 与 testcontainers 同源镜像；启动与 `/ready` 显式校验 schema 版本、扩展与中文 `text_config`，失败 fail-fast。
- [工具并发与幂等复杂] → 最小实现用数据库唯一约束 + 进程内信号量/限流；分布式场景列为扩展；测试覆盖并发同 key、超时、重试。
- [SSRF/路径穿越绕过] → 自定义 DialContext 二次校验、拒绝重定向到私网、统一路径规范化测试；测试含 IPv4/IPv6/内网/元数据地址。
- [日志脱敏遗漏] → 集中 `redaction` helper + 日志测试扫描密钥/PII 标记；code review 检查。
- [Go 依赖增加] → 按 ADR 0000 锁定最小必需集（GORM v2 与 postgres 驱动（内部 pgx）、golang-migrate、Viper、x/time/rate、x/sync、testcontainers-go）；不残留未使用 `go.mod` 依赖，新增依赖需许可确认。
- [文档/报告工作量大] → 模板化、脚本校验、按阶段增量；I5 只做基线，不提前堆细节。

## Migration Plan

1. 先按冻结的 I4 契约写契约/回归测试作为基线（旧实现已删除，仅可在 git tag `i4-gateway` 查阅，不复制代码）。
2. 建平台包与 apperror/错误码 fixture/契约测试，再在 `cmd/`+`internal/` 从零实现 gateway，保持 `/v1/chat` 契约。
3. 建 toolservice（migration→repository→domain→service→handler）与 Python 分层/工具编排，接入 `make check`。
4. 加 compose/Dockerfile/.env.example/docs I5 落点/测试报告；跑通 mock e2e、race、drill。
5. 回滚策略：I5 无数据库破坏性变更；部署失败回退到上一镜像 tag；PostgreSQL 迁移向前追加并保持 N-1 应用兼容（expand-contract），破坏性变更拆到后续版本；`schema_migrations` 可追溯，迁移失败 fail-fast/dirty 处理与 `pg_dump`/`pg_restore` 按 runbook 执行，回退/前滚路径在测试报告记录。

## Test Plan（正面 / 反面 / 对抗 / 补充）

**测试替身**：Python fake `ToolExecutor`/`LLMClient`/fake clock/sleep、httpx `MockTransport`、FastAPI mock 服务；Go `httptest.Server`（slow/5xx/timeout/SSE 断流）、testcontainers-go PostgreSQL 17 自定义镜像或 `TEST_DATABASE_URL`（缺失环境显式失败）、假时钟/可配置限流；mock LLM 服务；Docker 用于数据库测试/compose/e2e，单测不依赖真实网络。

| 类型 | 场景/用例（示例） | 层级与落点 |
|---|---|---|
| 正面 | 并发 3 工具耗时≈最慢；工具成功回填；toolservice calculator/search_docs 成功；幂等重放；`/health`/`/ready` 200；req_id 贯通 | Python domain/service 单测、Go handler/service 单测、契约测试、mock e2e |
| 反面 | 工具超时/部分失败；未知工具/非法参数；4xx 不重试；限流 429；依赖不可用 `/ready` 503；请求体超限 413；prod mock 启动失败 | service 单测、httptest、配置单测、compose 负向检查 |
| 对抗 | 工具结果/参数注入；路径穿越；SSRF 内网/元数据；超大/畸形 JSON；重复调用/超轮数；同幂等键并发/冲突；伪造 principal；panic/密钥泄露扫描；日志脱敏 | 安全单测/集成、race、契约扫描、e2e 故障注入 |
| 补充 | `go test -race`；取消/断开；migration 空库/升级/重复/失败/dirty；`EXPLAIN (ANALYZE, BUFFERS)` 索引命中；PostgreSQL `pg_dump`/`pg_restore` 恢复；审计追踪；架构/import 检查；docs-check；优雅退出 | integration、race、drill 脚本、架构检查、测试报告 |

**入口/退出**：入口=代码可编译、lint 通过、mock/fixtures 就绪；退出=`make check` 全绿、核心 Requirement/Scenario 追踪 100%、无 blocker/critical、测试报告完成。

**不测项及原因**：真实 LLM/网络稳定性（smoke 可选 `RUN_REAL_LLM=1`，不计入核心门禁）；分布式限流/跨实例幂等（后置）；K8s/生产监控平台（后置）；真实业务数据（不引入，仅合成）。

## Documentation Updates（I5）

- 新建：`docs/development.md`、`docs/environment.md`、`docs/operations.md`、`docs/security.md`、`docs/testing.md`、`docs/adr/README.md` + `0001-python-agent-go-shell-single-writer.md` + `0003-layered-architecture-and-error-model.md`、`docs/runbooks/{README,service-unavailable,upstream-timeout-sse-disconnect,migration-failed,postgres-backup-restore}.md`、`docs/templates/test-report.md`、`docs/test-reports/README.md`、`docs/test-reports/YYYY-MM-DD-add-tool-core.md`。`docs/README.md`、`docs/database.md` 初版与 `docs/adr/0000-tech-stack.md` 已在规格同步阶段建立；I5 扩展 `database.md`（表/索引/观测/回退与演练）、补充演练日期索引与报告链接。
- 更新：`docs/architecture.md`（补充拓扑/时序/分层落地与状态）、`docs/contracts.md`、`contracts/error-codes.json`、`contracts/sse-events.json`、`docs/roadmap.md`、`README.md`。
- 文档检查：`make docs-check` 已在 task 1.0 提供基线（相对链接、必需标准文件、契约 JSON）；I5 task 6.3 扩展必需章节、报告模板章节/Requirement 覆盖、脱敏模式，并接入 `make check`。

## Open Questions

- 自定义 PostgreSQL 17 镜像中中文分词扩展（`zhparser`/`pg_jieba`）的许可与构建在 I7/I7.5 首日用合成评测确认并固化；I5 只需 `pgvector` + `pg_textsearch` + 扩展校验与 `/ready` 契约，不改变 I5 spec。
- `http_get` 在 I5 是否默认启用取决于 SSRF 测试完成度；默认可在 dev/test 用 allowlist 启用，prod 需显式配置；不影响 `tool-execution`/`tool-service` 契约。
