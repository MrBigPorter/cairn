# 环境与配置基线

> 状态：初版（2026-12-21）——IM 首版（`im` profile）的环境权威入口；完整环境矩阵与生产安全总原则见 [architecture.md](architecture.md) §6.1，技术栈与配置优先级见 [ADR 0000](adr/0000-tech-stack.md) §2.5，数据库所有权与迁移纪律见 [database.md](database.md)，Go 配置校验细则见 [standards/go-engineering.md](standards/go-engineering.md) §4。
> 本文件是环境变量表与本地环境约定的唯一权威来源；实现、`.env.example`、compose 与部署配置必须与本表同步。

## 1. 环境维度与部署 Profile

环境由两个正交维度组成：

- **`APP_ENV`**：`dev` / `test` / `staging` / `prod`，只控制安全严格度、mock 许可、日志形态、seed/reset 与生产闸门；取值含义与矩阵沿用 [architecture.md](architecture.md) §6.1，不在此复制。
- **部署 profile**：控制实际启动的运行角色。`APP_ENV` 不负责开关模块，profile 不改变 `APP_ENV` 的安全语义。

| Profile | 运行角色 | 说明 |
|---|---|---|
| `im`（首版） | Go `gateway` + PostgreSQL 17 | 最小可运行单元；IM 的构建、启动、测试与就绪只依赖这两个角色 |
| `ai`（后续可选） | 独立 Python `agent` 及按需的 toolservice/ragservice/models 等 | 仅显式启用时叠加；不参与 IM 首版构建、启动、测试或 `/ready` |

- **IM profile 明确不包含**：Python、LLM/embedding/rerank/vision 服务、models profile、R2、toolservice、ragservice、Redis、Celery、外部消息队列。
- **业务能力不是环境开关**：按 app 的语音、仅人工、未来是否允许 AI 参与等能力开关属于数据库能力策略（B3），不得通过环境变量覆盖或模拟。
- **参考应用不是部署单元**：业务接入不启动独立进程、不拥有 IM 表，只通过 app、principal、能力策略和外部业务引用接入。

## 2. 配置加载与归属

### 2.1 优先级与校验

- 配置在 composition root 一次性加载为强类型对象，显式构造注入；禁止全局单例和 import 时读环境变量或连库。
- 优先级固定：默认值 < 非密钥可选文件 < 本地开发 `.env` < 进程环境；生产密钥只从环境变量或受控密钥注入读取。
- 校验失败必须 fail-fast，并一次性聚合报告全部非法项；测试直接注入配置，不依赖进程环境变量。
- `.env`、`.env.*` 不提交（`.env.example` 除外）；`.env.example` 只放合成值或空值，禁止真实凭据。

### 2.2 命名空间与归属

| 命名空间 | 归属 | 规则 |
|---|---|---|
| 通用 | 所有运行角色 | `APP_ENV`、`SERVICE_NAME`、`VERSION`、`LOG_LEVEL` 等 |
| `GATEWAY_*` | Go gateway 进程 | 监听地址、数据库连接、连接池、超时与优雅退出等 |
| `AUTH_*` | Go gateway 平台身份与鉴权（IM 与后续 AI 共用） | 平台访问令牌签名密钥/密钥标识/轮换验签密钥、令牌 TTL 与仅 dev/test 的 mock 身份开关；由 Go gateway 独占读取，具体键在 B1 身份实现任务 5.1 与 `.env.example`/配置校验同批登记；鉴权键不放入 `IM_*`，也不以单一环境变量枚举接入平台或身份提供方 |
| `IM_*` | IM 能力模块 | 仅进程级资源上限与连接/超时等参数；具体业务规则按对应阶段规格冻结后登记，不作为能力策略开关 |
| `AGENT_*` / `LLM_*` / `EMBEDDING_*` / `RERANK_*` / `VISION_*` 等 | Python AI 运行时（后续 `ai` profile） | 只由 Python composition root 读取；模型 API key 不得注入 gateway，数据库凭据不得注入 Python |
| `R2_*` / `MODELS_*` 等 | 后续 AI/RAG 服务 | 仅未来 `ai` profile；IM 不读取、不校验 |

## 3. IM Profile 变量表

### 3.1 通用与 Gateway

| 键名 | 默认值 / 合成值 | 必填 | 密钥 | 所属 / 说明 |
|---|---|---|---|---|
| `APP_ENV` | `dev` | 是 | 否 | 所有 profile；仅 `dev`/`test` 可使用 mock 与合成默认值 |
| `SERVICE_NAME` | `gateway` | 是 | 否 | 所有；规范服务名见 [naming-conventions.md](standards/naming-conventions.md) |
| `VERSION` | `0.1.0` | 是 | 否 | 构建时注入；用于日志、`/health`、镜像 tag 对照 |
| `LOG_LEVEL` | `info` | 是 | 否 | `prod` 禁止 debug 级别 |
| `GATEWAY_HTTP_ADDR` | `:8080` | 是 | 否 | gateway HTTP 监听地址；容器内固定端口，宿主映射另行配置 |
| `GATEWAY_DATABASE_URL` | `postgres://cairn_runtime:cairn_dev_password@127.0.0.1:5432/cairn_gateway?sslmode=disable` | 是 | 是（含凭据） | 运行时角色连接；prod 必须由环境/密钥注入且不得使用 dev 默认值 |
| `GATEWAY_MIGRATION_DATABASE_URL` | `postgres://cairn_migrator:cairn_dev_password@127.0.0.1:5432/cairn_gateway?sslmode=disable` | 迁移步骤必填 | 是（含凭据） | 仅迁移命令与受控 `identityctl` 运维命令使用；gateway 运行进程不得读取或持有该凭据 |
| `GATEWAY_HTTP_READ_HEADER_TIMEOUT_SECONDS` | `5` | 是 | 否 | HTTP 请求头读取超时（秒） |
| `GATEWAY_HTTP_READ_TIMEOUT_SECONDS` | `10` | 是 | 否 | HTTP 请求读取超时（秒） |
| `GATEWAY_HTTP_WRITE_TIMEOUT_SECONDS` | `10` | 是 | 否 | HTTP 响应写入超时（秒）；必须 ≥ `GATEWAY_READINESS_TIMEOUT_SECONDS` 且 ≤ `GATEWAY_SHUTDOWN_TIMEOUT_SECONDS` |
| `GATEWAY_HTTP_IDLE_TIMEOUT_SECONDS` | `30` | 是 | 否 | HTTP keep-alive 空闲超时（秒） |
| `GATEWAY_HTTP_REQUEST_TIMEOUT_SECONDS` | `5` | 是 | 否 | 单请求 deadline 超时（秒）；必须 > 0 且 ≤ `GATEWAY_HTTP_WRITE_TIMEOUT_SECONDS` |
| `GATEWAY_HTTP_MAX_BODY_BYTES` | `1048576` | 是 | 否 | 请求体最大字节数；必须 > 0，超限由 handler 映射为 `PAYLOAD_TOO_LARGE` |
| `GATEWAY_HTTP_RATE_LIMIT_RPS` | `10` | 是 | 否 | 每客户端令牌桶补充速率（请求/秒）；必须 > 0 且为有限数 |
| `GATEWAY_HTTP_RATE_LIMIT_BURST` | `20` | 是 | 否 | 每客户端令牌桶突发容量；必须 > 0 |
| `GATEWAY_CORS_ALLOWED_ORIGINS` | 空 | 否 | 否 | 逗号分隔的精确 origin 白名单（如 `https://app.example.com,http://localhost:3000`）；默认空表示不启用 CORS；拒绝 `*`、路径、尾斜杠、userinfo 与非 http(s) scheme |
| `GATEWAY_READINESS_TIMEOUT_SECONDS` | `2` | 是 | 否 | `/ready` 与业务就绪闸门探针超时（秒）；必须 ≤ `GATEWAY_HTTP_WRITE_TIMEOUT_SECONDS` |
| `GATEWAY_SHUTDOWN_TIMEOUT_SECONDS` | `10` | 是 | 否 | 优雅退出超时（秒）；必须 ≥ `GATEWAY_HTTP_WRITE_TIMEOUT_SECONDS` |
| `GATEWAY_DB_CONNECT_TIMEOUT_SECONDS` | `5` | 是 | 否 | PostgreSQL 单连接建立超时（秒） |
| `GATEWAY_DB_MAX_CONNS` | `10` | 是 | 否 | 运行时连接池最大连接数；必须 > 0 |
| `GATEWAY_DB_MIN_CONNS` | `1` | 是 | 否 | 运行时连接池最小连接数；必须 ≥ 1 且 ≤ `GATEWAY_DB_MAX_CONNS` |
| `GATEWAY_DB_CONN_MAX_LIFETIME_SECONDS` | `300` | 是 | 否 | 连接最大存活时间（秒） |
| `GATEWAY_DB_STATEMENT_TIMEOUT_MILLISECONDS` | `5000` | 是 | 否 | 会话级 `statement_timeout`（毫秒） |
| `GATEWAY_DB_LOCK_TIMEOUT_MILLISECONDS` | `2000` | 是 | 否 | 会话级 `lock_timeout`（毫秒） |
| `GATEWAY_DB_IDLE_TRANSACTION_TIMEOUT_MILLISECONDS` | `10000` | 是 | 否 | 会话级 `idle_in_transaction_session_timeout`（毫秒） |

- 所有超时与连接池数值必须大于 0（最小连接数至少为 1），并按上表预算不变量校验；聚合错误只报键名，不回显 URL 或密码。

### 3.1.1 平台级身份与鉴权（`AUTH_*`，gateway 独占读取）

| 键名 | 默认值 / 合成值 | 必填 | 密钥 | 所属 / 说明 |
|---|---|---|---|---|
| `AUTH_TOKEN_SIGNING_KEY` | `cairn_dev_only_token_signing_key_not_for_production_2026` | staging/prod 显式必填 | 是 | 平台访问令牌 HMAC-SHA256 签名密钥；长度 ≥32 字节；dev/test 可用合成默认值或测试注入，staging/prod 拒绝缺失、弱密钥、默认值与示例值 |
| `AUTH_TOKEN_SIGNING_KEY_ID` | `dev-1` | staging/prod 显式必填 | 否 | 当前签名 `kid`，非空规范化标识（字母数字开头，可含 `.` `_` `-`，≤64 字符）；不得与 previous keys 的 `kid` 冲突；staging/prod 拒绝 dev/示例默认标识 |
| `AUTH_TOKEN_PREVIOUS_VERIFY_KEYS` | 空 | 否 | 是（含密钥） | 可选逗号分隔 `kid:key` 列表，仅用于轮换窗口验签旧 token，绝不用于签发；每项密钥 ≥32 字节，`kid` 合法且不重复、不与当前 `kid` 冲突；staging/prod 拒绝弱/默认/示例密钥 |
| `AUTH_TOKEN_TTL_SECONDS` | `900` | 是 | 否 | 平台访问令牌有效期（秒），范围 `60`–`3600`；无 refresh token |
| `AUTH_MOCK_IDENTITY_ENABLED` | `false` | 是 | 否 | 仅 `dev`/`test` 可显式开启的 mock 身份来源适配器开关；`staging`/`prod` 必须为 `false`，`true` 时启动失败 |

- API Key 不是环境变量：`app`、`app_identity_sources` 与 API Key（仅 `key_prefix` + SHA-256 `key_hash`、scopes）存数据库，由受控运维 CLI `go run ./cmd/identityctl` 创建；不写入迁移、启动 seed 或 `.env.example` 示例真实值。
- 多平台与多身份来源通过数据库 app/API Key/`app_identity_sources` 和适配器区分，不用单个环境变量枚举；后续 `ai` scope 复用同一 `AUTH_*` 配置与平台访问令牌。
- 校验错误只包含键名与非法原因，不回显签名密钥、previous keys、Key ID 以外的密钥值；`AUTH_*` 只由 gateway composition root 读取。
- `IM_*` 命名空间由 B2–B7 按阶段冻结具体键后登记；B1 不预设消息/附件等多阶段业务上限。

### 3.2 PostgreSQL 17（本地 compose 与测试）

| 键名 | 默认值 / 合成值 | 必填 | 密钥 | 说明 |
|---|---|---|---|---|
| `DATABASE_IMAGE` | `postgres:17.7@sha256:2006493727bd5277eece187319af1ef82b4cf82cf4fc1ed00da0775b646ac2a4` | 是 | 否 | 官方 PostgreSQL 17 固定 tag + digest；不启用 pgvector/`pg_textsearch`/中文分词扩展。RAG/AI profile 的扩展镜像另行登记，不纳入 IM |
| `POSTGRES_DB` | `cairn_gateway` | 是 | 否 | gateway 独占数据库 |
| `POSTGRES_USER` | `cairn_migrator` | 是 | 否 | 迁移/owner 角色，拥有 DDL 权限；不应被 runtime 使用 |
| `POSTGRES_PASSWORD` | `cairn_dev_password` | 是 | 是 | 迁移/owner 角色密码；仅 dev/test 合成默认值，prod 不使用弱默认值，不提交真实值 |
| `POSTGRES_RUNTIME_PASSWORD` | `cairn_dev_password` | 是 | 是 | `cairn_runtime` 角色密码；由 PostgreSQL 初始化脚本创建角色；prod 不使用弱默认值 |
| `POSTGRES_HOST_PORT` | `5432` | 本地 compose 是 | 否 | 本机端口冲突时可覆盖；prod 不直接暴露数据库端口 |
| `TEST_DATABASE_URL` | 空 | 集成测试必填 | 是（可能含凭据） | 可选的独立 PostgreSQL 17 测试库；裸 `go test` 缺少时显式跳过集成用例，`make test-integration` 缺少时必须失败 |

- 本地角色分离：`cairn_migrator` 负责迁移/DDL，`cairn_runtime` 仅拥有所需 DML 与序列权限、无 DDL、非超级用户；runtime 连接 URL 使用运行时角色。
- 数据库命名、迁移不可变、expand-contract 与备份恢复纪律以 [database.md](database.md) 为准。

### 3.3 后续 AI Profile（IM 不读取、不校验）

以下变量在 [.env.example](../.env.example) 中可能已出现，但只属于未来 `ai` profile；IM profile 不得读取、必填校验或纳入 `/ready`：

- Gateway 的 AI 上游：`AGENT_BASE_URL`、`TOOL_SERVICE_BASE_URL`、`RAG_SERVICE_BASE_URL`、`AGENT_HTTP_ADDR`。
- Python LLM/模型配置：`LLM_*`、`EMBEDDING_*`、`RERANK_*`、`VISION_*`。
- 模型服务与运行开关：`MODELS_*`、`INFINITY_*`、`RUN_REAL_LLM`。
- 工具/RAG 与异步任务：`TOOL_SERVICE_*`、`RAG_SERVICE_*`、`TOOL_*`、`TASK_*`、`INGEST_*`、`INGESTION_*`。
- 对象存储：`R2_*`（仅未来 Go ragservice 持有，IM 不注入）。
- 内部服务鉴权与短时资源 URL：`INTERNAL_TOKEN`、`RAG_INTERNAL_TOKEN`、`INTERNAL_TOKEN_TTL_SECONDS`、`ASSET_URL_TTL_SECONDS`；IM 首版为单一 gateway 进程，内部服务鉴权与附件 URL 在需要时按 B1/B7 规格登记，不由当前 IM profile 默认要求。

## 4. 本地拓扑与端口/卷

```text
本地 dev（im profile）
  host client ──> gateway (:8080) ──> PostgreSQL 17 (cairn_gateway)
                                     └─ 数据卷 cairn_pgdata
```

| 项目 | 约定 |
|---|---|
| 服务名（compose） | `postgres`、`migrate`（一次性迁移）、`gateway`；不使用 `toolsvc`/`ragsvc`/`python` 等旧名 |
| 宿主端口 | gateway `8080`（由 `GATEWAY_HTTP_ADDR` 决定）；PostgreSQL `POSTGRES_HOST_PORT` 默认 `5432`，可覆盖 |
| 数据卷 | 命名卷保存 PostgreSQL 数据；仅 dev/test 可重建，重建前明确为破坏性操作；prod 使用受控数据卷/备份恢复点 |
| 角色初始化 | `deploy/docker/postgres/init/01-create-runtime-role.sh` 在数据卷首次初始化时创建非超级用户 `cairn_runtime`，仅授予连接、schema 使用与 DML/序列权限，撤销 `CREATE`，不授予 DDL |
| 迁移顺序 | `migrate` 一次性服务使用 `GATEWAY_MIGRATION_DATABASE_URL` 先于 gateway 执行，成功退出后 gateway 才启动；gateway 运行时使用 `GATEWAY_DATABASE_URL`，不执行 DDL/AutoMigrate |
| 网络 | dev 本地可暴露 gateway 与（仅本地）PostgreSQL 端口；staging/prod 只允许受控入口访问 gateway，数据库不直接暴露 |
| AI 服务 | 不在 IM profile 中；未来 `ai` profile 以独立 compose overlay/编排显式叠加，不改变 IM 最小启动命令 |

## 5. 就绪、安全闸门与日志脱敏

- **`/health`**：进程存活探针，不检查外部依赖；响应只含服务名与版本。
- **`/ready`**：检查当前 profile 已启用的依赖——数据库连接、迁移版本/非 dirty 状态、必要配置；任一失败返回 503 且不执行副作用。IM-only 模式下不得把未启用的 AI/工具/RAG 服务纳入检查。
- **启动校验**：非法或缺失的必填配置在一次错误聚合中报告并 fail-fast；运行时角色无法连接数据库或数据库不可用时拒绝进入就绪状态。
- **生产安全闸门（`APP_ENV=prod`）**：
  - 禁止 `debug` 日志、mock 身份（含 `AUTH_MOCK_IDENTITY_ENABLED=true`）、示例数据库密码和未设置的必要密钥；
  - 镜像使用固定 tag/digest、非 root、`.dockerignore` 排除 `.env`/`.git`/敏感目录；
  - 迁移先备份并保留恢复点；禁止 seed/reset/清理脚本进入生产；
  - 错误响应与日志不得包含 DSN、密码、token、完整消息正文或内部堆栈；只记录脱敏摘要和 `request_id`/`error_code` 等固定字段；
  - `/ready` 通过后方可接入流量；AI profile 未启用不影响 IM 放行。
- 日志字段、请求上下文与统一错误体以 [contracts.md](contracts.md) 和 [standards/go-engineering.md](standards/go-engineering.md) §2/§3/§6 为准。

## 6. 变更规则

- 新增、改名或删除环境变量，必须在同一变更中更新本表、`.env.example` 与消费方配置校验；未登记键不得被代码读取。
- 环境/profile 边界变化必须同步 [architecture.md](architecture.md)、[adr/0000-tech-stack.md](adr/0000-tech-stack.md) 与对应 OpenSpec change；业务开关变更走能力策略规格，不修改本表来绕过服务端策略。
- 测试与 CI 环境不得依赖开发者本机 `.env`；只使用注入配置、合成数据与独立测试数据库。
