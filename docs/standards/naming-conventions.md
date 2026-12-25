# 命名规范（企业级基线）

本文件是仓库内目录、文件、服务、包、环境变量、数据库对象、契约 fixture 与文档命名的唯一标准。所有新增文件必须遵守；I1–I4 旧实现与历史文档已删除（保留于 git 历史与 tag `i4-gateway`），工作区按本规范从零落文件。

总原则：

1. **可预测**：看路径就能判断属于哪个服务、哪一层、什么角色、是否测试。
2. **不缩写**：禁止 `svc/toolsvc/ragsvc/repo/util/err/cfg/tmp/id` 等自造缩写；使用完整单词。
3. **不堆泛名**：禁止 `utils/`、`common/`、`helpers/`、`misc/`、`models.py`、`dto.go`、`guard.go`、`tx.go`、`row_mapper.go` 这类无业务语义文件。
4. **一文件一主职责**：文件名表达“哪个业务对象 + 什么角色”，角色由所在层和固定后缀共同表达。
5. **同一概念跨语言同名**：服务、领域、配置前缀、日志字段在 Go/Python/文档/契约中使用同一个词，不各自起名。
6. **外部契约不随内部重命名**：HTTP 路径、SSE 事件名、错误码、工具名是对外契约，改名只走契约版本演进，不因内部文件名调整而变化。

## 1. 文档、契约与规格

| 类别 | 规则 | 示例 |
|---|---|---|
| 文档与指南 | kebab-case，按“职责”命名，不用课程/代号隐喻 | `docs/architecture.md`、`docs/roadmap.md`、`docs/development.md`、`docs/environment.md`、`docs/database.md`、`docs/operations.md`、`docs/security.md`、`docs/testing.md` |
| 专项标准 | 放在 `docs/standards/`，kebab-case | `docs/standards/naming-conventions.md` |
| 功能讲解文档 | 放在 `docs/features/`，kebab-case，按功能/能力命名 | `docs/features/im-capability-policy.md` |
| 全局总纲 | 固定为 `docs/architecture.md`（原 `docs/agent-core-map.md`） | 服务边界、分层与错误治理、能力表、扩展边界 |
| 迭代路线 | 固定为 `docs/roadmap.md`（原 `docs/curriculum.md`） | 迭代目标、验收、讲解要点 |
| 当前任务 | 固定为 `docs/current-task.md`，只记录当前阶段/下一步/最近完成，不复述规格 | 当前迭代与任务快照 |
| 变更台账 | 固定为 `docs/changes/README.md`，记录活跃/归档 change 导航与关联 | 状态、归档路径、主 spec、测试报告、关键决策 |
| 模板 | 放 `docs/templates/`，kebab-case，不带 `template` 冗余后缀 | `docs/templates/test-report.md` |
| ADR | `docs/adr/NNNN-kebab-title.md`，编号递增不复用 | `0001-python-agent-go-shell-single-writer.md` |
| Runbook | `docs/runbooks/kebab-symptom.md`，按故障症状命名 | `postgres-backup-restore.md`、`rag-index-rebuild.md`、`embedding-version-switch-rollback.md` |
| 测试报告 | `docs/test-reports/YYYY-MM-DD-<change-id>.md` | `2026-12-20-add-tool-core.md` |
| 契约说明 | 固定 `docs/contracts.md` | 接口、请求头、错误码、SSE、兼容规则 |
| 机器可读契约 fixture | `contracts/` 下 kebab-case `.json` | `contracts/error-codes.json`、`contracts/sse-events.json` |
| OpenSpec change | `openspec/changes/<verb-led-kebab-id>/` | `add-tool-core`、`add-minimal-rag` |
| OpenSpec capability | `specs/<kebab-capability>/spec.md` | `specs/human-in-the-loop/spec.md` |
| 历史资料 | 不入工作区；旧实现与 I1–I4 历史文档保存在 git tag `i4-gateway` | 需要时 `git show i4-gateway:<path>` |

## 2. 服务名与目录名

**规范服务名**（Go/Python/文档/容器/日志 `service` 字段统一）：

| 服务 | 职责 | 代码目录 | 容器服务名 |
|---|---|---|---|
| `agent` | Python Agent 大脑（LLM、循环、工具编排、RAG 编排、评测） | `python/src/cairn/` | `agent` |
| `gateway` | Go 对外唯一入口、SSE、会话/审批/转人工/任务状态宿主 | `go/cmd/gateway/`、`go/internal/apps/gateway/`、`go/internal/modules/`（见 [architecture.md](../architecture.md) §7.2） | `gateway` |
| `toolservice` | Go 工具执行服务（原 `toolsvc`） | `go/cmd/toolservice/`、`go/internal/apps/toolservice/`、`go/internal/modules/tool/`（规划 I5） | `toolservice` |
| `ragservice` | Go RAG 存储服务，Postgres + pgvector 唯一写者（原 `ragsvc`） | `go/cmd/ragservice/`、`go/internal/apps/ragservice/`、`go/internal/modules/rag/`（规划 I7） | `ragservice` |
| `mock` | 仅 dev/test 的 OpenAI 兼容替身，禁止 prod | `mock/` | `mock` |
| `postgres` | pgvector 数据库容器 | —（无 Go/Python 源码） | `postgres` |

- Go 模块根位于 `go/`：`go/go.mod` 声明 `module github.com/MrBigPorter/cairn/go`，仓库根不放 `go.mod`；导入路径以该模块前缀开头（如 `github.com/MrBigPorter/cairn/go/internal/platform/config`）。
- Go 模块内目标结构为三层（路径相对模块根 `go/`）：`internal/platform/<concern>/`（跨服务基础设施）、`internal/modules/<capability>/`（中台能力域：`identity`、`im`、`conversation`、`tool`、`rag`、`task`、`audit`）、`internal/apps/<process>/`（进程壳：`gateway`、`migrate`、`identityctl` 及未来 `toolservice`、`ragservice`、`taskworker`）。`migrate-go-module-layout` 已完成整体迁移，`internal/gateway` 已删除，目录白名单清零；所有新增/移动代码必须直接落位目标结构，禁止重建 `gateway/**` 或 `transport/`。目标目录以 [architecture.md](../architecture.md) §7.2 为唯一目录树与归属表，由 `go/test/architecture` 检查。
- 新代码不落到 `internal/<service>/` 这类按服务平铺目录，不建 `go/pkg/`、顶层 `models/`/`model/`、`errors/`、`response/`、`middleware/`、`cache/`、`bloom/`、`common/`、`shared/`、`utils/`、`helpers/`、`misc/`；不设通用 `transport/` 目录，协议错误映射、鉴权与凭据解析放模块 `handler/`。小工具统一落 `internal/platform/<名称>`（如 `apperror`、`response`、`cache`、`bloom`）。
- Dockerfile：`deploy/docker/<service>.Dockerfile`（`agent.Dockerfile`、`gateway.Dockerfile`、`toolservice.Dockerfile`、`ragservice.Dockerfile`）。
- compose 文件：`deploy/docker/compose.yaml`（dev/test）、`deploy/docker/compose.prod.yaml`（prod-like overlay）。
- Make target：kebab-case，使用规范服务名（`serve-agent`、`serve-gateway`、`serve-toolservice`、`serve-ragservice`、`test-rag`）。
- 不允许 `toolsvc/ragsvc/python` 作为目录名、容器名、服务名或日志字段值。

## 3. Go 命名

### 3.1 目录与包

- 平台包一律单层全称目录，不用缩写：`internal/platform/{apperror,response,httpx,requestcontext,requestid,middleware,websocket,config,logging,redaction,crypto,identifier,clock,version,database,cache,bloom,objectstore,httpclient,worker,resilience,metrics,tracing,pagination,testsupport}/`；子实现只允许在明确的第二层（如 `cache/memory/`、`cache/redis/`、`bloom/redis/`），`redis/` 等预留目录不提前创建。
- 目标结构中，业务能力放 `internal/modules/<capability>/`，内部按层分目录：`handler/ service/ domain/ repository/`；可选适配目录 `token/ executor/ storage/ client/ adapter/`、`repository/model/`。`model/` 仅放 DB 行/GORM record/表名且仅由本模块 repository 导入；model 字段类型直接对应 PostgreSQL 列（`uuid.UUID`/`*uuid.UUID`、可空 `*string`、`database.JSONB`/`database.TextArray`），可引用 `github.com/google/uuid` 与 `internal/platform/database`，不暴露 `pgx`/`pgtype`，转换只在 repository mapper 完成；domain 模型在 `domain/`，HTTP DTO+显式 mapper 在 `handler/<resource>_dto.go`；禁止新增通用 `transport/` 目录，模块错误映射、鉴权与凭据协议文件放 `handler/`；跨模块只允许提供方 `adapter/` 引用消费方 `domain` 端口接口。
- 进程壳放 `internal/apps/<process>/`：HTTP 进程为 `{app,config,router}/`，CLI/worker 为 `{app,config}/`（如需）；`cmd/<process>/main.go` 只做入口。
- 单模块文件过多或出现独立数据所有权/生命周期时，经设计确认后可拆为 `internal/modules/<capability>/<subdomain>/{domain,service,repository,handler}/`；不得未经设计新增顶层目录。
- 包名与目录名一致，全小写单词，不用下划线；禁止 `utils/`、`common/`、`shared/`、`helpers/`、`misc/`、`pkg/` 等泛名目录。

### 3.2 文件命名

| 层/目录 | 规则 | 示例 |
|---|---|---|
| 命令入口 | `cmd/<service>/main.go`（只做 flags/信号/退出码） | `go/cmd/gateway/main.go` |
| 进程壳 | `apps/<process>/{app,config,router}/<concern>.go`；进程级探针放 `router/` | `apps/gateway/app/app.go`、`apps/gateway/router/router.go`、`apps/gateway/router/health_handler.go` |
| Handler | `<resource>_handler.go`（只做绑定/调用一个 service/写响应） | `chat_handler.go`、`handoff_handler.go`、`metrics_handler.go` |
| DTO + mapper | `<resource>_dto.go`（请求/响应 DTO 与显式 mapper 同文件） | `chat_dto.go`、`approval_dto.go` |
| 模块协议辅助 | 错误映射固定 `handler/errors.go`；鉴权/凭据协议适配用明确语义文件名 `handler/authentication.go`、`handler/credentials.go` | `identity/handler/errors.go`、`identity/handler/authentication.go`、`identity/handler/credentials.go` |
| 模块适配 | `<concern>.go`（`token/`、`executor/`、`storage/`、`client/`、`adapter/`） | `identity/token/jwt.go`、`im/adapter/participant_provisioner.go` |
| 响应/错误编码辅助 | 不建 handler 本地 `response.go`；成功响应走 `platform/response`，错误走 `platform/apperror` | `platform/response/response.go`、`platform/apperror/error.go` |
| Service | `<resource>_service.go` | `session_service.go`、`approval_service.go` |
| Worker/Executor/Hub | `<resource>_worker.go`、`<resource>_executor.go`、`<resource>_hub.go` | `task_worker.go`、`task_executor.go`、`task_event_hub.go` |
| Domain | 按聚合/概念命名：`<aggregate>.go`、`<concept>.go`；端口与错误分别 `ports.go`、`errors.go` | `session.go`、`handoff.go`、`task.go` |
| Repository | `<resource>_repository.go`；事务辅助 `transaction.go`；行映射 `mappers.go` | `session_repository.go`、`task_event_repository.go` |
| DB model | `repository/model/<resource>.go`（仅 repository 导入） | `identity/repository/model/principal.go` |
| Client | `<upstream>_client.go`，上游用规范名或明确 provider | `agent_client.go`、`http_get_client.go` |
| Middleware | `<concern>.go`（通用中间件在 `platform/middleware`；鉴权适配在 `modules/identity/handler/`） | `recovery.go`、`request_context.go`、`access_log.go`、`body_limit.go` |
| 平台包 | `<concern>.go` | `config/config.go`、`logging/logging.go`、`apperror/error.go`、`response/response.go`、`cache/cache.go`、`bloom/bloom.go`、`database/postgres.go`、`database/migrate.go`、`identifier/identifier.go` |
| Migration | `go/migrations/<service>/NNNN_<verb>_<object>.sql`（+ `.down.sql` 对应项） | `go/migrations/ragservice/0001_create_rag_schema.sql` |
| 测试 | domain 同包 `<source>_test.go`；其他包按被测概念命名；集成/契约测试放 `go/test/<layer>/`，命名为 `<feature>_test.go` | `go/test/integration/rag_index_test.go`、`go/test/contract/error_envelope_test.go` |

- 禁止的文件名：`dto.go`、`guard.go`、`tx.go`、`row_mapper.go`、`postgres_repo.go`、`python_client.go`；禁止缩写包名 `apperr`、`idgen`、`testutil`，统一用全称 `apperror`、`identifier`、`testsupport`、`redaction`。
- 禁止新增 `transport/` 目录；原 `internal/gateway/transport`、`internal/gateway/middleware` 已随迁移删除，`go/test/architecture` 拒绝重建。
- domain 目录禁止按语法种类归堆的文件名：`types.go`、`entities.go`、`enums.go`、`constants.go`、`validation.go`、`models.go`、`common.go`、`helpers.go`；常量、枚举与校验规则放在所属聚合/概念文件中，端口与错误分别用 `ports.go`、`errors.go`。
- domain 目录下同包测试文件必须有同名源文件（`X_test.go` 对应 `X.go`）；`architecture_test.go` 等专门测试文件显式例外。由 `go/test/architecture` 自动检查，新增例外须先更新本规范与检查；原 B1 泛名文件例外已清零，不得再引入。
- 从零实现时先写契约/行为测试，再按层落地文件（见各 change 的测试计划与目录映射）。

### 3.3 符号命名

- 导出类型/函数/常量 PascalCase，未导出 camelCase；接口名用能力名（`AgentClient`、`ToolExecutor`、`SessionRepository`），不强制 `I` 前缀。
- 函数/方法名必须一眼看出 CRUD 动作：创建用 `Create*`、读取用 `Get*`/`List*`、更新用 `Update*`、删除用 `Delete*`；不存在才创建用 `Create*IfAbsent`，加锁读取用 `Get*ForUpdate`。避免 `Ensure*`、`Advance*`、`Insert*` 等需要额外翻译的命名；已有 `Find*` 可保留，但新增读取方法用 `Get*`/`List*`。改接口名需同步 `ports.go`、change 的 `design.md` 端口表与 `tasks.md`。
- 方法名必须自带操作对象，并用数据库动作措辞：读/改能力策略用 `GetCurrentPolicy`/`UpdatePolicy`，不省略 `Policy`；一次方法写多张表或关键字段时，在名称里写出目标表或字段（`CreateVersionAndUpdateHead` 表示插入版本并更新 head）；追加写事件用 `Create<Event>`（`CreatePolicyAuditEvent`）对齐底层 `CreateAuditEvent`。领域动作（`Authorize*`、`Validate*`）保留自然动词，不硬套 CRUD。
- 错误变量/构造器：`ErrNotFound`、`NewValidationError`；错误码常量与 `contracts/error-codes.json` 一致（`CodeInvalidRequest` 等）。
- 测试函数：`Test<Type>_<Behavior>`，表驱动子测试用行为短语。

## 4. Python 命名

- 模块与文件 snake_case；包目录小写无下划线。
- 分层：`api/`（协议）、`services/`（用例）、`domain/`（纯领域）、`infrastructure/`（适配器）、`eval/`（评测）。
- 角色后缀：

| 层/目录 | 规则 | 示例 |
|---|---|---|
| 路由 | `routers/<resource>_router.py` | `chat_router.py`、`rag_router.py`、`health_router.py` |
| API Schema | `schemas/<resource>_schema.py` | `chat_schema.py`、`rag_schema.py` |
| Service | `services/<domain>_service.py` | `chat_service.py`、`tool_execution_service.py`、`rag_service.py`；原 `tool_orchestrator.py` 统一改为 `tool_execution_service.py` |
| Domain | `domain/<aggregate_or_concept>.py`；子域目录内按概念命名；错误与端口固定 `errors.py`、`ports.py` | `domain/message.py`、`domain/agent/loop.py`、`domain/rag/chunking.py` |
| LLM/Embedding 适配 | `<provider>_client.py` / `<provider>_embedder.py` | `openai_client.py`、`mock_client.py`、`openai_embedder.py`、`mock_embedder.py` |
| 工具适配 | `tools/<role>.py`，Go 服务客户端用规范服务名 | `local_tool_executor.py`、`tool_service_client.py`；原 `go_tool_client.py` 统一改名 |
| RAG 存储客户端 | `rag/rag_service_client.py`（原 `rag_store_client.py`） | 类 `RagServiceClient`（原 `RagStoreClient`） |
| 可观测 | `observability/{logging.py,redaction.py}` | — |
| 配置 | `config/settings.py` | — |
| 评测 | `eval/runner.py`、`eval/cases/<capability>_cases.json` | `core_loop_cases.json`、`rag_cases.json` |
| 测试 | `tests/{unit,integration,contract,e2e}/test_<module>.py`；替身 `tests/fakes/fake_<port>.py` | `test_chunking.py`、`fake_llm_client.py` |

- 禁止：`api/error_handlers.py`（改用 `api/exception_handlers.py`）、`domain/models.py`（拆为具体领域文件）、`tool_orchestrator.py`（改为 `tool_execution_service.py`）、`go_tool_client.py`（改为 `tool_service_client.py`）、`rag_store_client.py`（改为 `rag_service_client.py`）、`registry.py`（改为 `tool_registry.py`）。
- 类名 PascalCase；Protocol/端口以能力命名（`LLMClient`、`ToolExecutor`、`EmbeddingClient`、`Reranker`、`VisionClient`、`RagServiceClient`）；常量 UPPER_SNAKE_CASE。
- 日志字段与 Go 完全一致（snake_case：`req_id/session_id/error_code/duration_ms/...`）。

## 5. 数据库与 migration

- 目录按**拥有该数据的服务**划分，不按数据库引擎划分（I5 起全部 PostgreSQL 17，每服务独立数据库）：
  - `go/migrations/toolservice/`（`cairn_toolservice`）
  - `go/migrations/gateway/`（`cairn_gateway`）
  - `go/migrations/ragservice/`（`cairn_ragservice`，含 pgvector/`pg_textsearch`/中文分词配置）
- 文件：`NNNN_<verb>_<object>.sql`（golang-migrate，成对 `.up.sql`/`.down.sql` 或团队约定格式），序号在服务目录内递增、不复用；合并后不可修改；禁止 `0001_init.sql`、`0002_sessions.sql` 这类不带动作或按版本含糊命名。
- 设计基线、索引矩阵与迁移测试矩阵见 [database.md](../database.md)。

| 阶段 | 文件 | 内容 |
|---|---|---|
| I5 | `go/migrations/toolservice/0001_create_tool_tables.sql` | documents/file_index、idempotency_keys、audit_events、索引；schema_migrations 由 golang-migrate 维护 |
| I6 | `go/migrations/gateway/0001_create_state_tables.sql` | sessions、messages、message_events、approvals、handoffs、idempotency_keys、audit_events、索引 |
| I7 | `go/migrations/ragservice/0001_create_rag_schema.sql` | rag_documents、rag_document_versions、rag_chunks、rag_index_meta、rag_embedding_versions、预建向量代际表/归档表与 HNSW 索引（默认 1024 维）、btree/partial unique 索引 |
| I7 | `go/migrations/ragservice/0002_create_bm25_index.sql` | `CREATE INDEX CONCURRENTLY idx_chunks_content_bm25 ... USING bm25(content) WITH (text_config='cairn_zh', k1=1.2, b=0.75)` 与任务表/租约索引（按独立并发索引流程） |
| I7.5 | `go/migrations/ragservice/0003_create_asset_and_job_tables.sql` | assets/refs、job 租约/队列索引、审计、R2 对象键约束 |
| I8 | `go/migrations/gateway/0002_create_task_tables.sql` | tasks、task_events 及租约/队列/审计索引 |

- 表/列 snake_case；表名复数；主键 `<entity>_id`（单表主键可 `id`）；时间戳 `TIMESTAMPTZ` `<verb>_at`（UTC）；JSONB 列 `<name>_json`（明确 schema）；布尔列 `is_<state>` 或 `has_<thing>`；向量代际表 `rag_embeddings_g<id>`，归档表 `rag_embeddings_archive_g<id>`。
- 索引：`idx_<table>_<purpose>`（如 `idx_chunks_content_bm25`）；唯一：`uq_<table>_<purpose>`；外键：`fk_<table>_<ref_table>`；检查约束：`ck_<table>_<rule>`；partial index 使用 `WHERE` 限定并写明用途。
- migration 由所属服务用 golang-migrate 在启动前或独立命令执行（迁移角色与运行时角色分离）；seed 不进 migration，放 `scripts/` 且校验 `APP_ENV != prod`。

## 6. 环境变量、契约与日志

- 环境变量 UPPER_SNAKE_CASE，按服务/能力前缀：
  - 通用：`APP_ENV`、`SERVICE_NAME`、`VERSION`、`LOG_LEVEL`、`INTERNAL_TOKEN`（共享内部令牌；服务专属覆盖用 `<SERVICE>_INTERNAL_TOKEN`）。
  - 服务运行配置：`GATEWAY_*`、`TOOL_SERVICE_*`、`RAG_SERVICE_*`、`AGENT_*`。
  - 能力配置：`TOOL_*`（工具循环/执行策略，Python 侧）、`RAG_*`（检索/切分策略）、`EMBEDDING_*`（默认维度 1024/BGE-M3）、`RERANK_*`、`VISION_MODE`、`LLM_*`、`HANDOFF_OPERATOR_PRINCIPALS`。
  - 存储/模型：`R2_*`（endpoint/bucket/access key，仅 Go ragservice 持有）、`MODELS_*`/`INFINITY_*`（模型服务端点与 revision）、`TEST_DATABASE_URL`（测试库覆盖）。
  - 禁止 `TOOLSV_*`、`RAGSV_*`、`PYTHON_*` 作为服务前缀。Python 服务地址统一 `AGENT_BASE_URL`，工具服务地址 `TOOL_SERVICE_BASE_URL`，RAG 服务地址 `RAG_SERVICE_BASE_URL`，各服务数据库连接 `<SERVICE>_DATABASE_URL`（如 `GATEWAY_DATABASE_URL`、`TOOL_SERVICE_DATABASE_URL`、`RAG_SERVICE_DATABASE_URL`；旧名对照见第 8 节，仅作历史记录）。
- 配置优先级（Go Viper）：默认值 < 非密钥可选文件 < 本地开发 `.env` < 进程环境；生产密钥只从环境变量读取；每个键显式 `BindEnv`；`.env.example` 与环境变量表注明键名、默认值、是否必填、是否密钥。
- 契约常量：错误码 UPPER_SNAKE_CASE（`INVALID_REQUEST`），SSE 事件 snake_case（`tool_call`、`approval_required`、`handoff_required`），请求头 `X-<Name>`（`X-Request-Id`），JSON 字段 snake_case。
- 日志字段与事件名：字段 snake_case（`ts/level/service/req_id/session_id/task_id/event/upstream/status/duration_ms/error_code/attempt`）；事件名 `snake_case`（`request_start`、`tool_end`、`stream_end`）；指标名 `snake_case` + 单位后缀（`http_requests_total`、`http_request_duration_ms`）。

## 7. 脚本、配置与测试产物

- Shell 脚本：`scripts/<domain>/<verb-object>.sh`，kebab-case，必须可执行、`set -euo pipefail`、非 prod 校验；如 `scripts/ops/prod-gate.sh`、`scripts/ops/drill-full-backup-restore.sh`。
- OpenSpec change 的 `tasks.md`、`design.md` 中引用路径必须使用本规范的最终文件名，不保留旧名。
- 测试用例编号 `TC-<stage>-<capability>-<NNN>`；测试报告必须记录实际 commit/tag、命令退出码与证据路径。
- 新增文件若不属于本规范任何一类，先在 `docs/standards/naming-conventions.md` 增补规则，再落文件。

## 8. 历史参考：旧名 → 新名对照

> 仅用于查阅 git tag `i4-gateway` 中的旧实现与历史文档，不参与现行命名规则；新增文件一律使用新名。

| 旧名 | 新名 |
|---|---|
| `docs/agent-core-map.md` | `docs/architecture.md` |
| `docs/curriculum.md` | `docs/roadmap.md` |
| `docs/templates/test-report-template.md` | `docs/templates/test-report.md` |
| `contracts/error_codes.json` | `contracts/error-codes.json` |
| `contracts/sse_events.json` | `contracts/sse-events.json` |
| `toolsvc` / `ragsvc` | `toolservice` / `ragservice` |
| `TOOLSV_*` / `PYTHON_BASE_URL` / `RAG_STORE_URL` / `RAG_DATABASE_URL` | `TOOL_SERVICE_*` / `AGENT_BASE_URL` / `RAG_SERVICE_BASE_URL` / `RAG_SERVICE_DATABASE_URL` |
| `platform/{apperr,idgen,testutil,db,redact}` | `platform/{apperror,identifier,testsupport,database,redaction}` |
| `client/python_client.go`、`PythonClient` | `client/agent_client.go`、`AgentClient` |
| `go_tool_client.py`、`GoToolClient` | `tool_service_client.py`、`ToolServiceClient` |
| `rag_store_client.py`、`RagStoreClient` | `rag_service_client.py`、`RagServiceClient` |
| `tool_orchestrator.py`、`ToolOrchestrator` | `tool_execution_service.py`、`ToolExecutionService` |
| `api/error_handlers.py` | `api/exception_handlers.py` |
| `routers/*.py`、`schemas/*.py`（无角色后缀） | `<resource>_router.py`、`<resource>_schema.py` |
| `domain/models.py` | 按聚合拆分的领域文件（`message.py`、`tool.py`、`session.py` 等） |
| `repository/db_repo.go`、`postgres_repo.go`、`tx.go`、`row_mapper.go` | 按聚合拆分的 `<resource>_repository.go`、`transaction.go`、`mappers.go` |
| `migrations/{legacy,postgres}/000N_*.sql` | `migrations/<service>/NNNN_<verb>_<object>.sql` |
| `docs/runbooks/db-backup-restore.md` | `docs/runbooks/postgres-backup-restore.md` |
| `deploy/docker/python.Dockerfile` | `deploy/docker/agent.Dockerfile` |
