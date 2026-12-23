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
- 非密钥可选文件为版本化的 [deploy/docker/gateway.yaml](../deploy/docker/gateway.yaml)，容器内只读挂载到 `/etc/cairn/gateway.yaml` 并由 `gateway -config` 加载；该文件只放非密钥运行参数，禁止密码、签名密钥、数据库连接串。
- 校验失败必须 fail-fast，并一次性聚合报告全部非法项；测试直接注入配置，不依赖进程环境变量。
- `.env`、`.env.*` 不提交（`.env.example` 除外）；`.env.example` 只放合成值或空值，禁止真实凭据。本地 `.env` 仅作为开发个人覆盖/密钥文件，不承载非密钥默认值。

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

> `deploy/docker/gateway.yaml` 是 gateway 非密钥运行参数的版本化基线。下表 `GATEWAY_HTTP_*`、`GATEWAY_READINESS_TIMEOUT_SECONDS`、`GATEWAY_SHUTDOWN_TIMEOUT_SECONDS`、`GATEWAY_DB_*`（除 `GATEWAY_DATABASE_URL`）与 `AUTH_TOKEN_TTL_SECONDS` 的默认值由该文件提供；进程环境变量（Compose `environment:` 或开发 shell）仍是覆盖层。密钥、数据库 URL、CORS、日志级别、`APP_ENV` 等环境相关项不得写入该 YAML。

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

**配置注入与读取**

```text
deploy/docker/gateway.yaml（版本化非密钥运行参数）
        │ compose 只读挂载 → /etc/cairn/gateway.yaml
        │ gateway -config 读取
dev: 仓库根 .env（可选，gitignored，仅本地个人覆盖/密钥）
类生产/线上: 仓库根 .env.prod / 远端 /opt/cairn/.env.prod（workflow 写入密钥/部署差异）
        │ Makefile / workflow 显式传 --env-file
        ▼
docker compose 插值 ${VAR} → 各服务 environment:
        ▼
gateway config.Load（进程环境 > -config YAML > dev/test -dotenv > 默认值）
```

- compose 文件不写 `env_file:`；`--env-file` 只负责插值，各服务通过 `environment:` 显式接收变量，避免 gateway 拿到迁移数据库 URL 等无关变量。
- gateway 的 `environment:` 只保留通用项与密钥/部署差异（`APP_ENV`、`SERVICE_NAME`、`VERSION`、`LOG_LEVEL`、`GATEWAY_DATABASE_URL`、`GATEWAY_CORS_ALLOWED_ORIGINS`、`AUTH_TOKEN_*`、`AUTH_MOCK_IDENTITY_ENABLED`）；HTTP/DB 超时、限流、连接池与 `AUTH_TOKEN_TTL_SECONDS` 由只读挂载的 `gateway.yaml` 提供。
- 开发 `.env` 继续保留给 `make serve-gateway` / `make migrate-local` source，以及 dev Compose `--env-file` 插值，但只放本地个人覆盖和密钥（例如 `APP_ENV`、`LOG_LEVEL`、本机 `GATEWAY_*_DATABASE_URL`、`POSTGRES_*`、`AUTH_*`、`AUTH_MOCK_IDENTITY_ENABLED`）；不提交、权限 `600`。由于进程环境优先级高于 `-config` YAML，在 `make serve-gateway` 下旧 `.env` 中残留的 `GATEWAY_HTTP_*`/`GATEWAY_DB_*`/`AUTH_TOKEN_TTL_SECONDS` 仍会覆盖 `gateway.yaml`（dev Compose 只传递 `environment:` 显式列出的键，不会传入这些旧键），想以 YAML 为基线时删除对应旧键即可。生产不使用开发 `.env`。
- prod compose 固定 `APP_ENV=prod`、`AUTH_MOCK_IDENTITY_ENABLED=false` 与各服务 `SERVICE_NAME`；只有 `${VAR}` 形式才从 env 文件取值。
- 手动运行需位于仓库根或显式传 `--env-file`，否则 Compose 从当前工作目录查找默认 `.env`。Go 读取入口为 `go/internal/platform/config/config.go`，staging/prod 忽略 `-dotenv`，只认进程环境覆盖 `gateway.yaml`。

### 4.1 生产/类生产部署（`compose.prod.yaml`）

| 项目 | 约定 |
|---|---|
| 环境文件 | 仓库根目录 `.env.prod`（被 `.gitignore` 的 `.env.*` 忽略）；模板为 `deploy/docker/prod.env.example`。只放密钥与部署差异（数据库凭据、签名密钥、`LOG_LEVEL`、`GATEWAY_CORS_ALLOWED_ORIGINS`、`POSTGRES_DB`/`POSTGRES_USER` 等），非密钥运行参数见 `gateway.yaml`。文件权限必须为 `600`（目录 `700`），禁止提交、打包进镜像或作为 Docker build arg/artifact 上传。本地生成的 `.env.prod` 只用于本地类生产验证，真实生产值由 GitHub Environment secrets 或受控密钥管理器提供 |
| 非密钥配置 | `deploy/docker/gateway.yaml` 版本化、无密钥；compose 将其只读挂载到 `/etc/cairn/gateway.yaml`，gateway 以 `-config /etc/cairn/gateway.yaml` 加载，提供 HTTP 超时/请求体/限流、readiness/shutdown、DB 连接池/会话超时与 `AUTH_TOKEN_TTL_SECONDS`。部署 workflow 与 compose 同批同步到 `/opt/cairn/deploy/docker/gateway.yaml` |
| 格式 | 每行 `KEY=VALUE`，不使用 `export`；值不得含换行，且不要含 `$`（Compose `--env-file` 会做变量插值，导致密钥被改写；部署 workflow 会直接拒绝含换行或 `$` 的值）。`POSTGRES_PASSWORD`/`POSTGRES_RUNTIME_PASSWORD` 会被拼进 PostgreSQL 连接 URL，必须使用 URL-safe 字符；`AUTH_TOKEN_SIGNING_KEY` 必须是 `APP_ENV=prod` 校验接受的高熵强密钥（`>=32` 字节）；模板占位符会被 prod 校验拒绝 |
| 注入方式 | 见 §4「配置注入与读取」；staging/prod 下 gateway 忽略 `-dotenv`，进程环境覆盖 `gateway.yaml`。部署脚本/编排必须把密钥以进程环境注入容器，gateway 不接收 `GATEWAY_MIGRATION_DATABASE_URL`；非密钥参数不要写进 `.env.prod` 或 compose `environment:` |
| 必填密钥 | `POSTGRES_PASSWORD`、`POSTGRES_RUNTIME_PASSWORD`、`AUTH_TOKEN_SIGNING_KEY`、`AUTH_TOKEN_SIGNING_KEY_ID`；Compose 使用 `${VAR:?message}` fail-closed，缺失时在 `compose config`/启动前直接失败 |
| 可选密钥与轮换 | `AUTH_TOKEN_PREVIOUS_VERIFY_KEYS` 仅在密钥轮换验签期设置；`GATEWAY_CORS_ALLOWED_ORIGINS` 默认空。清空可选键时应同时从 `.env.prod` 删除该行，避免旧值残留 |
| 固定值与隔离 | `compose.prod.yaml` 固定 `APP_ENV=prod`、`AUTH_MOCK_IDENTITY_ENABLED=false`、`SERVICE_NAME` 分别为 `gateway`/`migrate`；`gateway.yaml` 只读挂载且不含密钥；`migrate` 只拿迁移凭据，`gateway` 只拿 runtime 凭据；`gateway`/`migrate` 使用 `read_only`、`cap_drop: ALL`、`no-new-privileges`；PostgreSQL 不发布宿主端口，数据卷为 `cairn_prod_pgdata`；gateway 只绑定 `127.0.0.1:8080`，由前置反向代理/入口对外 |
| 镜像变量 | `GATEWAY_IMAGE`（Compose 插值变量，不传进 gateway 进程，默认 `ghcr.io/mrbigporter/cairn-gateway:latest`）指定 gateway/migrate 共用镜像；`VERSION` 同时作为构建参数与容器内版本信息；`DATABASE_IMAGE` 默认 PostgreSQL 17 固定 tag + digest |
| 本地命令 | `make prod-config`（仅校验插值）、`make prod-build`、`make up-prod`（先迁移后启动 gateway 并等待 ready）、`make prod-migrate`、`make stop-prod`；`COMPOSE_PROD_ENV` 可覆盖环境文件路径。等价命令：`docker compose --env-file .env.prod -f deploy/docker/compose.prod.yaml ...` |

### 4.2 GitHub Actions 自动部署

`.github/workflows/deploy-gateway.yml` 在 `main` 分支的 `go/**`、`deploy/docker/**` 或本 workflow 变化时，以及手动 `workflow_dispatch` 时运行：

1. `build` job 构建并推送 `linux/amd64` 镜像到 GHCR：tag 为 `ghcr.io/mrbigporter/cairn-gateway:<git-sha>` 与 `:latest`，`VERSION` build arg 为 commit SHA。
2. `deploy` job 绑定 GitHub `production` environment，先把 `deploy/docker/compose.prod.yaml`、`deploy/docker/gateway.yaml` 与 PostgreSQL 初始化脚本 `deploy/docker/postgres/init/01-create-runtime-role.sh` 同步到目标主机 `/opt/cairn`（与 compose 中的相对 bind mount 路径一致），再通过 SSH 把 secrets/vars 写入 `/opt/cairn/.env.prod`（`umask 077`、`mktemp` + `awk` 原子替换、`chmod 600`，不打印值；空值会删除对应旧键，用于清理轮换密钥或 CORS）。`.env.prod` 只写密钥与部署差异，非密钥参数由 `gateway.yaml` 提供。随后拉取目标镜像，启动 postgres、执行一次性迁移、重建 gateway 并等待 `/ready`；gateway 启动失败时尝试回滚到上一个镜像（仅回滚容器镜像，不回滚已应用的数据库迁移）。

GitHub `production` environment 需要配置：

| 类型 | 名称 | 说明 |
|---|---|---|
| secret | `SSH_HOST`、`SSH_USERNAME`、`SSH_PRIVATE_KEY` | 部署主机与 SSH 凭据；`SSH_PORT` 可选，默认 `22` |
| secret | `POSTGRES_PASSWORD`、`POSTGRES_RUNTIME_PASSWORD` | 数据库迁移角色与 runtime 角色密码 |
| secret | `AUTH_TOKEN_SIGNING_KEY`、`AUTH_TOKEN_SIGNING_KEY_ID` | 访问令牌签名密钥与密钥标识；`AUTH_TOKEN_PREVIOUS_VERIFY_KEYS` 可选，仅轮换期使用 |
| secret | `VPS_GHCR_PAT` | 可选；目标主机拉取私有 GHCR 镜像使用的只读 package token（写入 workflow 只用于 `docker login --password-stdin`） |
| variable | `POSTGRES_DB`、`POSTGRES_USER`、`LOG_LEVEL`、`GATEWAY_CORS_ALLOWED_ORIGINS` | 可选；省略时使用 `cairn_gateway`、`cairn_migrator`、`info`、空 CORS |

安全边界：

- `deploy/docker/gateway.yaml` 只含非密钥运行参数并随镜像版本化部署；`.env.prod` 与 `docker inspect`/容器环境变量对拥有 Docker daemon 或宿主机访问权限的用户可见；环境变量不是加密存储，必须限制宿主机登录、Docker socket/`docker` 组权限，并依赖 GitHub environment 的审批/分支保护规则控制谁能触发部署。当前应用未实现 `_FILE` 读取，不能宣称已使用 Docker secrets 文件注入。
- 工作流只在部署主机写入 `/opt/cairn/.env.prod`，不把该文件作为 artifact 上传；部署日志不输出 secret 值。轮换密钥时更新 GitHub environment secrets，并清空/删除旧键后重新部署。
- PostgreSQL 初始化脚本只在数据卷首次初始化时执行；已有数据卷上修改 `POSTGRES_PASSWORD`/`POSTGRES_RUNTIME_PASSWORD` 不会自动改数据库角色密码，需要先用迁移角色执行 `ALTER ROLE`（或按备份恢复流程重建数据卷），再更新 `.env.prod` 并重新部署。工作流的失败回滚只恢复上一个 gateway 镜像，数据库迁移按 expand-contract 前向兼容处理，不自动回退 schema。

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
- 新增或调整 gateway 非密钥运行参数默认值时，同步更新 `deploy/docker/gateway.yaml` 与该文件相关的配置测试；密钥/部署差异不得迁入 YAML。
- 环境/profile 边界变化必须同步 [architecture.md](architecture.md)、[adr/0000-tech-stack.md](adr/0000-tech-stack.md) 与对应 OpenSpec change；业务开关变更走能力策略规格，不修改本表来绕过服务端策略。
- 测试与 CI 环境不得依赖开发者本机 `.env`；只使用注入配置、合成数据与独立测试数据库。
