# Design

## Context

- I5–I7.5 已具备工具/状态/审批/版本化 RAG/多格式与混合检索核心；本 change 补长任务持久化与部署运维闭环，完成核心路线。
- 规范来源：[proposal.md](proposal.md)、`specs/*/spec.md`、[docs/architecture.md](../../../docs/architecture.md)、[docs/contracts.md](../../../docs/contracts.md)、[docs/database.md](../../../docs/database.md)、[ADR 0000](../../../docs/adr/0000-tech-stack.md)。
- 约束：Go gateway 为任务状态唯一写者，Python 无状态计算；任务表位于 gateway 独占的 PostgreSQL 17 数据库 `cairn_gateway`，使用 `FOR UPDATE SKIP LOCKED` 租约与 CAS/唯一约束保证并发安全（单实例进程内 worker 为最小验收，多实例调度优化后置）；禁止跨服务 SQL；复用现有错误码表，不发明新码；合成数据。

## Goals / Non-Goals

**Goals**

- 任务持久化/状态机/幂等提交/worker 租约与退避重试/取消/事件重放/崩溃恢复。
- 后台任务副作用边界（禁审批工具与副作用工具，稳定幂等键）。
- 全栈 compose、healthcheck、数据卷、内部网络、dev/prod-like profile、非 root 镜像。
- 版本注入与 `/v1` 兼容、migration 前置/expand-contract 回滚、prod 安全闸门、备份恢复与故障演练脚本化与文档闭环。
- 测试报告与全链路回归/演练汇总报告。

**Non-Goals**

- 不做分布式队列（Redis/NATS/SQS）、多实例 worker 协调、任务优先级/定时调度 UI、K8s/Helm、CI/CD 云流水线、镜像仓库、定时备份/PITR、跨地域灾备、灰度/蓝绿发布、任务类型插件系统。
- 不重写 I4–I7 接口语义；不引入真实生产数据或密钥。

## Decisions

### D1 目录与分层映射（I8 增量）

```text
go/cmd/gateway/main.go                      # 进程入口：flags/信号/退出码
go/internal/apps/gateway/app/               # composition root 增加 task repository/service/worker/hub 装配与优雅退出
go/internal/modules/task/
  handler/
    task_handler.go task_dto.go             # POST/GET /v1/tasks*、SSE /v1/tasks/{id}/events、cancel；仅协议/DTO/调用 service
  service/
    task_service.go                         # 提交/幂等/查询/列表/取消/订阅编排、归属校验、事件发布（hub）
    task_worker.go                          # worker pool、claim/租约/心跳/执行/重试退避/启动恢复/关闭排空
    task_executor.go                        # TaskExecutor 端口实现：agent_chat（调 Python 流式 /v1/chat）、rag_reindex（调 Python /v1/rag/reindex），映射进度/结果/错误
    task_event_hub.go                       # 进程内订阅：按任务广播，DB 重放与实时衔接去重
  domain/
    task.go                                 # Task/TaskStatus/TaskEvent/重试策略/取消规则/状态机（纯函数）
    errors.go ports.go                      # 领域错误；TaskRepository、TaskExecutor、TaskEventHub 端口、Clock
  repository/
    task_repository.go task_event_repository.go  # PostgreSQL 事务 claim（FOR UPDATE SKIP LOCKED）/更新 CAS/lease 续期/事件 seq 分配/恢复扫描；SQLSTATE 翻译；row mapper
go/migrations/gateway/0002_create_task_tables.sql  # tasks、task_events、队列/租约/dedupe/list 索引（golang-migrate 追加，不修改 0001）
go/internal/platform/version/version.go     # Version/Commit 变量（ldflags 注入）与 /health 使用
go/internal/platform/config/logging/middleware/apperror/...  # 扩展任务与版本配置
deploy/docker/
  agent.Dockerfile gateway.Dockerfile toolservice.Dockerfile ragservice.Dockerfile
  postgres.Dockerfile                       # 自定义 PostgreSQL 17 镜像（pgvector + pg_textsearch + 中文分词；锁 tag/digest；shared_preload_libraries）
  ingestion-worker.Dockerfile               # Docling/OCR 模型缓存卷、非 root、与 API 镜像分离
  compose.yaml                              # dev/test 全栈（mock、全部服务、自定义 PG17、可选 models profile(Infinity)、ingestion-worker、卷、healthcheck、内部网络）
  compose.prod.yaml                         # prod-like overlay：无 mock、仅 gateway 暴露、restart、非 root、只读根文件系统/cap_drop/资源限制
  .dockerignore (context root)              # 排除 .env/.git/.venv/__pycache__/node_modules/缓存/本地数据
scripts/ops/
  prod-gate.sh backup.sh restore.sh seed-dev-data.sh cleanup-dev-data.sh
  drill-task-crash.sh drill-full-backup-restore.sh
Makefile                                    # up/down/logs/e2e/prod-gate/backup/restore/check 等
```

**Python 侧变更极小**：`api/routers/chat_router.py` 识别 `X-Task-Id`/`X-Task-Mode: background` 请求上下文（由网关内部令牌保护，外部不可伪造）——限制工具集合为 `TASK_ALLOWED_TOOLS`（默认只读幂等工具）、拒绝审批工具（结构化 `FORBIDDEN` 工具结果/错误）、工具调用幂等键带 `task_id` 前缀；继续无状态、无数据库。若通过独立 `task_executor` 调用已有 `/v1/chat` 与 `/v1/rag/reindex` 即可满足，则优先零 Python 改动或仅新增该上下文校验。

**分层规则不变**：handler 薄；worker 属于 service（应用编排），不写 SQL，通过 TaskRepository 端口；domain 纯状态机/重试规则；repository 事务/CAS；composition root 注入 clock/executor/hub/worker 并发度；Python 不改分层边界。

### D2 任务数据模型与状态机（gateway PostgreSQL 17，`0002_create_task_tables.sql`）

任务属于 gateway 独占数据库 `cairn_gateway` 的追加迁移（golang-migrate 管理，不修改 `0001`；迁移/运行时角色分离，运行时无 DDL）；GORM v2 是唯一业务 SQL/事务 API：常规 CRUD 用模型，claim/租约/CAS/事件序号分配用同事务参数化 Raw/Exec/Clauses（pgx 仅平台驱动/连接池细节）。表使用 UUIDv7 ID、`TIMESTAMPTZ` UTC、JSONB 明确 schema。

```sql
CREATE TABLE tasks (
  id UUID PRIMARY KEY,
  tenant_id TEXT NOT NULL DEFAULT 'default',
  principal_id TEXT NOT NULL,
  type TEXT NOT NULL CHECK (type IN ('agent_chat','rag_reindex','rag_rebuild')),
  payload JSONB NOT NULL,
  state TEXT NOT NULL CHECK (state IN ('queued','running','retry','succeeded','failed','cancelled')),
  attempt INTEGER NOT NULL DEFAULT 0,
  max_retries INTEGER NOT NULL DEFAULT 2,
  next_run_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  lease_until TIMESTAMPTZ,
  heartbeat_at TIMESTAMPTZ,
  worker_id TEXT,
  cancel_requested BOOLEAN NOT NULL DEFAULT false,
  last_event_seq BIGINT NOT NULL DEFAULT 0,
  progress JSONB,
  result JSONB,
  error_code TEXT,
  error_message TEXT,
  dedupe_key TEXT,
  request_hash TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  started_at TIMESTAMPTZ,
  finished_at TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_tasks_owner_dedupe ON tasks (tenant_id, principal_id, dedupe_key) WHERE dedupe_key IS NOT NULL;
CREATE INDEX idx_tasks_queue ON tasks (next_run_at, id) WHERE state IN ('queued','retry');
CREATE INDEX idx_tasks_lease ON tasks (lease_until) WHERE state = 'running';
CREATE INDEX idx_tasks_owner_list ON tasks (tenant_id, principal_id, created_at DESC);
CREATE TABLE task_events (
  task_id UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
  seq BIGINT NOT NULL,
  event_type TEXT NOT NULL CHECK (event_type IN ('progress','done','error')),
  payload JSONB NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (task_id, seq)
);
```

- 对外 API `status` 映射：DB `queued`/`retry` 对外均为 `pending`（`attempt`/`next_run_at` 反映重试等待）；`running`/`succeeded`/`failed`/`cancelled` 同名。`progress`/`result`/`payload` 用 JSONB 且限制大小；`dedupe_key` 为幂等键规范化哈希（同 owner 唯一）。
- `attempt` 在每次 claim 时自增；最大执行次数 = `max_retries + 1`（`max_retries` 受 `TASK_MAX_RETRIES_LIMIT` 上限约束，默认 `TASK_DEFAULT_MAX_RETRIES=2`）。死信/人工重试：达最大执行次数后 `failed`（`error_code` 保留最后错误），管理员可按审计人工重试（重置 `state='queued'`、`attempt=0`、清 `lease_until/worker_id`、写审计，仅授权 principal）。
- 状态机（domain 纯函数）：`queued → running | cancelled`；`running → succeeded | failed | cancelled | queued | retry`（停机释放/可重试失败）；`retry → queued | cancelled`；终态不再迁移。`cancel_requested=true` 后：queued/retry 立即 `cancelled`；running 由 worker 观察/取消 context 后写 `cancelled`；终态取消幂等返回当前状态。
- Claim 使用 `FOR UPDATE SKIP LOCKED`（单条 SQL 或短事务）：
  ```sql
  WITH candidate AS (
    SELECT id FROM tasks
    WHERE state IN ('queued','retry') AND next_run_at <= now()
    ORDER BY next_run_at, id
    FOR UPDATE SKIP LOCKED
    LIMIT 1
  )
  UPDATE tasks t SET state='running', attempt=t.attempt+1, worker_id=$1,
    lease_until=now() + ($2::text)::interval, heartbeat_at=now(),
    started_at=COALESCE(t.started_at, now()), updated_at=now()
  FROM candidate c WHERE t.id=c.id RETURNING t.*;
  ```
  并发测试验证同一任务不会被两个 worker 同时领取；租约续期/终态写入均带 `worker_id` 与 `state='running'` CAS，失去租约的迟到结果更新 0 行被拒绝。唯一冲突 `23505` 映射幂等冲突/`CONFLICT`，`40001`/`40P01` 回滚后有界重试；所有事务受 deadline/`statement_timeout` 约束。
- 事件 `seq` 在事务内锁定 `tasks` 行后读取并递增 `last_event_seq`（或 `max(seq)+1` 经同一行锁串行化），写 `task_events` 后才发布 hub 通知，保证重放/实时衔接按 seq 有序；`progress` 同步更新 `tasks.progress` 供 GET。heartbeat 不写 `task_events`、不占业务 seq。
- 事务边界：service 调 repository `WithTx` 完成 claim、CAS 终态更新、事件追加、恢复扫描（`state='running' AND lease_until <= now()` 批处理，逐任务 `FOR UPDATE SKIP LOCKED` 更新为 `retry`/`queued` 或达上限 `failed`）。
- 保留/清理：最小版不自动删除历史任务，提供 `TASK_RETENTION_DAYS` 配置与运维清理脚本（仅非 prod 或授权运维，按 `(tenant_id, created_at)` 索引分批删除并写审计），避免无界增长写入 `operations.md`。

### D3 任务 API 与事件契约（增量，最终写入 `docs/contracts.md`）

- `POST /v1/tasks`（认证，`Idempotency-Key` 头可选或 body `idempotency_key`）请求 `{"type":"agent_chat"|"rag_reindex","input":{...},"max_retries?}`：
  - `agent_chat` input：`{"message":"..."}`（可选 `rag_enabled`/`top_k`? 最小仅 `message` 与可选 `"use_rag":bool`）；不创建/写入会话，幂等副作用仅结果本身上报；
  - `rag_reindex` input：`{}`（或 `{"tenant_id","mode"?}`，仅管理员/内部可用；普通 principal 提交 `rag_reindex` 返回 `403 FORBIDDEN`）；`rag_rebuild` 类似，调用 I7 新代际影子重建/续跑接口（仅管理员/内部）。
  - 成功：`202 Accepted` `{"task_id","type","status":"pending","created_at"}`；幂等重放：`200` 同结构 + `Idempotent-Replayed: true`；同键不同请求体 `409 CONFLICT`；未知类型/缺字段/超大输入 `400`/`413`。
- `GET /v1/tasks/{id}` → `{"task_id","type","status","attempt","max_retries","progress":{"seq","step","percent","message"?}?,"result":{...}?,"error":{"code","message","retryable"}?,"created_at","updated_at","started_at","finished_at"}`；越权/不存在 `404 NOT_FOUND`（不泄露存在性）。
- `GET /v1/tasks?status=&limit=&cursor=` → 仅当前 principal 任务摘要列表。
- `POST /v1/tasks/{id}/cancel` → `200 {"task_id","status"}`（pending 立即 cancelled；running 设置取消并返回 `202` 当前状态或最终 cancelled 以实现为准，契约固定：返回 `202 {"task_id","status":"cancelling"|"cancelled"}`；GET 确认最终态；终态幂等返回当前状态；越权 404）。
- `GET /v1/tasks/{id}/events`（SSE；支持 `?after_seq=` 与 `Last-Event-ID`，取较大合法值）：事件：
  - `event: progress` data `{task_id, seq, status, step?, percent?, message?}`（`seq` 任务内单调，`id:` 行等于 seq）；
  - `event: heartbeat` data `{ts}`；
  - 终态：`event: done` data `{task_id, status:"succeeded", result_summary?}`（`seq` 仍占号，或按实现把终态作为最后一条 task_event `done`；设计选择：终态写入 `task_events` 类型 `done`/`error`，`seq` 连续，SSE `id`=seq；`error` data 为统一错误体 `{code,message,request_id,retryable,task_id}`）；
  - 流在终态后 flush 并关闭；`after_seq` 超过最新时合法等待；负数/非数字 `400 INVALID_REQUEST`。客户端断开仅取消订阅，不取消任务。
- 任务 SSE 与 I6 会话 SSE 共用单 writer/心跳/空闲/终止约束；heartbeat 由网关生成，不分配业务 `seq`（或使用独立字段，设计定为 heartbeat 不属于 task_events，不占 `seq`，仅 SSE 层保活）。
- 错误码映射沿用：非法参数 `INVALID_REQUEST`、未认证 `UNAUTHORIZED`、越权 `NOT_FOUND`（隐藏存在性）或 `FORBIDDEN`、冲突 `CONFLICT`、过载/队列满 `SERVICE_UNAVAILABLE`/`RATE_LIMITED`、超时 `UPSTREAM_TIMEOUT`、上游不可用 `UPSTREAM_UNAVAILABLE`、工具/任务逻辑失败 `TOOL_FAILED`/`INTERNAL_ERROR`。`/health` 增加 `version`/`commit`/`environment`/`service` 字段（无敏感信息）。

### D4 Worker、重试、恢复与副作用边界

- Worker pool：启动 `TASK_WORKER_CONCURRENCY`（默认 2）个 goroutine，循环通过 `FOR UPDATE SKIP LOCKED` claim；可配置轮询间隔 `TASK_POLL_INTERVAL`，空闲退避；关闭时停止 claim、取消或等待在途（`SHUTDOWN_TIMEOUT` 内），未完成且非用户取消的任务释放租约回 `queued`/`retry`（占用一次 attempt，若达上限则 `failed`）。
- 租约/心跳：claim 时写 `worker_id`、`lease_until = now + TASK_LEASE_DURATION`、`heartbeat_at = now`；执行中按 `TASK_LEASE_HEARTBEAT` 续期（事务 CAS `WHERE id=$1 AND worker_id=$2 AND state='running' AND lease_until > now()` 更新 `lease_until/heartbeat_at`）；失去租约后的结果写入被 CAS 拒绝（日志 warn，不覆盖新 worker）。
- 恢复扫描：启动时 + 周期（`TASK_RECOVERY_INTERVAL`）扫描 `state='running' AND lease_until <= now`（`FOR UPDATE SKIP LOCKED` 分批）：若 `attempt >= max_retries+1` → `failed`（错误 `UPSTREAM_TIMEOUT`/`SERVICE_UNAVAILABLE` 安全 message，`reason=lease_expired`）；否则重置 `queued`/`retry`、`next_run_at=now`、清 lease/worker/心跳；记录恢复日志/事件（progress step=`recovering`）。
- 重试：`TaskExecutor` 返回错误分类；可重试集合 = `UPSTREAM_TIMEOUT`、`UPSTREAM_UNAVAILABLE`、`RATE_LIMITED`、`SERVICE_UNAVAILABLE`；其他（`INVALID_REQUEST`、`FORBIDDEN`、`CANCELLED`、`TOOL_FAILED` 非瞬时、未知逻辑错误）不重试直接 `failed`。退避 `TASK_RETRY_BASE_DELAY * 2^(attempt-1)` + 抖动，上限 `TASK_RETRY_MAX_DELAY`；可重试失败写 `state='retry'`（或 `queued`）与 `next_run_at` 到点前不 claim；取消优先于重试。
- 取消传播：worker 为每个任务创建可取消 context；取消 API 设置 `cancel_requested` 并通知 hub/信号表（进程内 map task_id→cancel func）；执行中 context cancel 传给 Python HTTP 请求（disconnect），executor 返回取消 → worker CAS 写 `cancelled`；若任务在取消前已成功则成功优先（文档说明）。
- 执行器：
  - `agent_chat`：从 gateway client 调 Python `/v1/chat`（带 `X-Internal-Token`、`X-Request-Id`、`X-Task-Id`、`X-Task-Mode: background`、`Idempotency-Key: task:{task_id}`、Deadline 由 `TASK_TIMEOUT` 设定）；消费 SSE：把 `tool_call`/`approval_required` 等映射为 `progress` 事件（step 名称、不含参数正文），收集最终文本为 `result={"answer": "...", "citations"?}`（RAG 引用若启用），被截断/超长则限制 `TASK_RESULT_MAX_CHARS`；Python 背景模式规则：工具白名单仅 `TASK_ALLOWED_TOOLS`（默认只读幂等工具；禁止审批工具与写操作），违规返回工具错误 `FORBIDDEN`，模型继续或失败；不生成人工审批。
  - `rag_reindex`：仅允许内部/管理员 principal（gateway 校验配置或 `X-Internal-Token` 触发）；调用 Python `/v1/rag/reindex`（携带受控管理员上下文与 tenant），进度至少 started/finished，结果保存统计摘要；天然幂等（同 hash/模型不重复索引）。
- 副作用防重：后台任务禁止有副作用/需审批工具；稳定幂等键 `task:{task_id}` 传给 Python/工具调用（若下游支持）；结果落库 CAS 仅一次；文档明确“恢复重试可能重复执行只读计算，但不会产生未受控副作用”。
- 资源/容量：worker 并发、任务队列长度（`TASK_MAX_PENDING`，超限提交返回 `503 SERVICE_UNAVAILABLE` 带 retryable）、输入/结果大小限制、任务超时；日志/指标低基数（提交/完成/失败/重试/恢复计数，不标 task_id/principal）。

### D5 部署、版本、迁移与生产闸门

- **Dockerfile**：每服务多阶段；Go：固定版本 `golang:1.27-alpine` builder（版本在环境文档锁定）→ distroless/alpine 运行（非 root UID、`CGO_ENABLED=0` 纯静态二进制，无 CGO 依赖）、`-ldflags "-s -w -X main.version=$VERSION -X main.commit=$GIT_SHA"`；Python API：固定 `python:3.12-slim` + uv 安装到 venv 的 builder → slim runtime 非 root、`PYTHONDONTWRITEBYTECODE`、不拷贝 `.env`/测试/缓存；ingestion worker 独立镜像（Docling/RapidOCR/pypdfium2/Pillow 与模型预置/缓存卷、NOTICE/LICENSE、非 root）；自定义 PostgreSQL 17 镜像固定基础镜像 tag/digest 与扩展版本；Infinity 镜像固定 tag/digest；`HEALTHCHECK` 由 compose 定义（无 shell 镜像用二进制/HTTP 探测）；`.dockerignore` 位于构建上下文根排除密钥、vcs、venv、缓存、本地卷、docs 中不必要文件、测试产物；镜像标签 `cairn/<svc>:<VERSION>-<GIT_SHA>`，仅本地 compat tag `latest` 不作为部署引用。
- **compose.yaml（dev/test）**：服务 `mock`、`agent`、`gateway`、`toolservice`、`ragservice`、`ingestion-worker`（I7.5，Python 无状态 worker，读取内部短时 URL/流，不持有 DB/R2 凭证）、`postgres`（自定义 PostgreSQL 17 镜像：pgvector + pg_textsearch + 中文分词，`shared_preload_libraries='pg_textsearch'`，锁定 tag/digest；初始化 `cairn_gateway`/`cairn_toolservice`/`cairn_ragservice` 三库、迁移角色与运行时角色分离；`pgdata` 卷；healthcheck `pg_isready`）、`models` profile（Infinity 单容器提供 BGE-M3 embedding 与 bge-reranker-v2-m3 rerank，固定模型 revision/权重缓存卷，`/ready` 校验；测试默认 mock/确定性实现，不依赖真实账号）；volumes `pgdata`、`models-cache`（不再有本地状态文件卷）；network 内部 `backend`（`internal: true`）+ 仅 gateway 发布端口（dev 可按需映射调试端口，prod 不映射）；healthcheck 指向各自 `/health`/`/ready`（liveness vs readiness 使用 ready 进行依赖判断，ready 检查 PG 连接/schema/扩展/模型配置）；`depends_on: condition: service_healthy` 与迁移先于服务启动；env 来自根 `.env.example`（不提交真实值）；`restart: unless-stopped`；R2 使用内部 fake/S3 兼容 endpoint 供测试，生产由 ragservice 持有真实 R2 凭证。
- **compose.prod.yaml（prod-like）**：合并 overlay：`APP_ENV=prod`、不启用 mock、models profile 按配置启用、删除 agent/toolservice/ragservice/ingestion-worker/postgres/Infinity 宿主端口、强制必填密钥（compose `${VAR:?err}` 语法 fail-fast，含各服务 `*_DATABASE_URL`/`INTERNAL_TOKEN`/`GATEWAY_API_KEYS`/`LLM_API_KEY`/`R2_*` 等）、只读根文件系统（可写卷/tmpfs 必要路径）、`cap_drop: ALL`/`no-new-privileges`、资源限制、`logging` json-file 大小轮转（或文档说明）、gateway 仅暴露指定端口（TLS 终止在本项目外由代理负责并说明）；R2 凭证只注入 ragservice。
- **版本**：`version` 包变量由 ldflags 注入（默认 `dev`/`unknown`）；Python 从 env `APP_VERSION`/`GIT_SHA`（构建参数注入镜像）读取；`/health` 返回 `{status:"ok", service, version, commit, environment}`；启动日志与请求日志带 `service/version`；`/ready` 检查依赖并返回各依赖安全状态（如 `{"status":"ready"|"not_ready","checks":{"gateway_db":"ok","python":"ok"}}`，检查 PostgreSQL 连接/schema 版本/必需扩展/text_config/活动模型配置，无 DSN）。
- **兼容治理**：`/v1` 下只做增量字段/新增接口/新 SSE 事件类型；删除字段/改语义/改状态码需 `/v2` 或通过 OpenSpec change 修改 contracts + fixtures + 全量契约回归。契约测试在 `make check` 中阻断破坏。
- **迁移与回滚**：I5–I8 所有服务均使用 PostgreSQL 17 + golang-migrate 版本化 SQL + embed，独立库与迁移目录/角色（`cairn_gateway`/`cairn_toolservice`/`cairn_ragservice`），禁止跨服务 SQL；迁移只向前追加、合并后不可修改；启动前校验 schema 版本与必需扩展（`vector`、`pg_textsearch`、中文分词 `text_config`），不兼容/dirty fail-fast；高风险迁移/破坏性 drop 前按 runbook 做已验证 `pg_dump` 备份（可用时 WAL/PITR），失败服务退出非 0 或 `/ready` 503 并按 runbook 恢复；遵循 expand-contract（N-1 应用可运行），应用发布稳定后清理旧结构需单独 change/版本；回滚顺序：回退应用到 N-1 → 旧版本可读 expand schema → 优先前滚修复或恢复已校验备份点，不盲目 down migration/不手工改生产数据；细节写入 `operations.md` 与 `database.md`。
- **prod 安全闸门** `scripts/ops/prod-gate.sh`（+ 单测/集成测试覆盖）：检查目标环境配置（`APP_ENV=prod`、禁止 mock LLM/embedding/vision、必填 secret 非空非默认弱值、`RAG_ADMIN_PRINCIPALS` 显式、`GATEWAY_METRICS_ENABLED` 受控、`R2_*` 与 `EMBEDDING_*`/`INFINITY_*` 配置完整、`VISION_MODE` 按需）；扫描 compose/镜像/`.dockerignore`（没有 `.env` 被打入，运行用户非 root，自定义镜像/模型 tag/digest 固定）；启动冒烟校验日志 JSON、错误不含堆栈、敏感标记不出现、`/health` 不含密钥、`/ready` 校验数据库/扩展/模型；输出清单，任一失败退出非 0；接入 `make prod-gate` 与发布文档清单，测试中通过/失败用例均覆盖。
- **备份/恢复/清理脚本**（`scripts/ops/`，带 `set -euo pipefail`、路径参数、默认 dry-run 提示、依赖 docker compose 与匹配 PostgreSQL 17 主版本的 `pg_dump`/`pg_restore`/`psql`，固定通过容器执行或明确前置文档；不依赖其他本地数据库工具）：
  - `backup.sh`：对 `cairn_gateway`、`cairn_toolservice`、`cairn_ragservice` 分别执行匹配版本的 `pg_dump`（custom 格式，含 schema/扩展/数据），输出目录带 UTC 时间戳与校验（文件存在/非空/pg_dump 退出码、checksum），写 manifest（库/迁移版本/大小，不含密钥）；R2 元数据与对象一致性核对/保留说明写入 manifest/notes（真实 R2 由运维按 runbook 核对，测试用 fake）。
  - `restore.sh <backup_dir>`：要求显式确认参数，停止应用服务，按角色/库顺序 `pg_restore` 并重建迁移/运行时权限，保持卷权限，启动并等待 `/ready`，核对计数/检索/任务状态/迁移版本；恢复失败中止并保留原数据备份提示。
  - `seed-dev-data.sh`/`cleanup-dev-data.sh`：第一步检查 `APP_ENV`（缺失或 `prod` 直接拒绝退出非 0），仅操作合成数据/dev 库；输出计划并执行；prod 拒绝测试；清理按表/迁移版本安全范围执行。
  - 演练脚本 `drill-task-crash.sh`、`drill-full-backup-restore.sh` 编排 compose 与 API 调用，输出 PASS/FAIL 摘要并写入报告证据；文档记录命令与预期。

### D6 错误映射、日志脱敏与演练矩阵

| 场景 | 错误/状态 | 日志/指标 |
|---|---|---|
| 未知类型/参数/after_seq 非法 | `INVALID_REQUEST` 400 | warn，无正文 |
| 未认证/越权任务或管理操作 | `UNAUTHORIZED` 401 / `FORBIDDEN` 403 / `NOT_FOUND` 404 | warn，不泄露存在性 |
| 幂等冲突 | `CONFLICT` 409 | warn |
| 队列满/worker 饱和 | `SERVICE_UNAVAILABLE` 503 retryable | warn + gauge/counter |
| 任务执行瞬时失败 | 内部重试，不对外暴露直到终态 | task_retry counter，含 attempt |
| 任务终态失败 | 与触发错误一致的 code（`UPSTREAM_TIMEOUT`/`UPSTREAM_UNAVAILABLE`/`TOOL_FAILED`/`FORBIDDEN`/`INTERNAL_ERROR`），SSE `error` | task_finish counter + 安全 message |
| PostgreSQL 约束冲突/死锁/租约过期 | `23505`→`CONFLICT`；`40001`/`40P01` 有界重试；租约过期恢复 | warn/error 含 SQLSTATE（无 SQL/参数） |
| 取消 | 任务 `cancelled`；SSE 对已连接订阅者发 `done`? 设计：终态事件用 `done` data.status=`cancelled` 或 `error` code `CANCELLED`；契约固定为 `done` data `{status:"cancelled"}`（取消不是错误） | info，不记 error |
| 迁移失败/依赖未就绪 | 启动退出非 0 / `/ready` 503 `SERVICE_UNAVAILABLE` | error 含安全原因 |
| panic/未知 | `INTERNAL_ERROR` 500/SSE error | 堆栈仅内部日志 |

- 脱敏复用平台 `platform/redaction`；任务 input/result 不写日志全文；日志带 `req_id/task_id（仅内部日志，低基数指标不标）/attempt/version/service`；`/metrics` 只低基数标签。
- **数据演练矩阵**（每个必须有脚本/步骤、预期、实际记录、runbook 与上次演练日期）：migration 空库/上一版本/重复/失败 dirty 阻断；PostgreSQL 17 三库 `pg_dump`/`pg_restore` 全栈备份恢复与 R2 一致性核对；杀 gateway 容器/重启 `pgdata` 卷保留与恢复；任务中断恢复/租约过期回收/重试上限/人工重试；幂等提交重放与恢复不重复副作用；依赖故障（Postgres/toolservice/Python/Infinity/models profile 停止）降级与恢复；取消传播；开发数据 seed/reset 仅非 prod；生产安全闸门检查；全链路 e2e。

## Risks / Trade-offs

- [多实例 worker 与租约边界] → 表结构与 `FOR UPDATE SKIP LOCKED`/CAS/部分唯一约束支持多实例安全领取；本阶段只验收单实例进程内 worker，多实例扩展需补充公平调度/限流验收并在文档说明。
- [任务恢复可能重复只读计算] → 限制后台工具为只读幂等、稳定幂等键、结果 CAS 一次写；副作用工具需扩展审批/任务编排（不在核心）。
- [compose prod-like 非真正生产平台] → 文档明确 K8s/Secret Manager/TLS/监控为后置；prod 闸门覆盖本项目可控的安全底线。
- [脚本依赖宿主/容器工具（pg_dump/pg_restore）] → 固定通过匹配版本的 PostgreSQL 17 容器执行或明确前置并在 development/environment 文档列出；缺失或版本不匹配时报错清晰。
- [演练/文档工作量大] → 模板+脚本化+docs-check；每项演练一次跑通并记录，不堆叠未执行步骤。
- [镜像/基础版本漂移] → 实现首日锁定精确 tag/digest 并记录在 environment.md；定期更新作为维护项。
- [后台任务审批缺失] → 明确策略拒绝审批工具并在测试与文档说明，避免绕过人工审批的安全退化。
- [多服务数据库运维复杂度] → 单 PostgreSQL 17 实例、独立数据库/角色/迁移目录与统一备份脚本；禁止跨服务 SQL 由架构/权限测试验证；运维文档与 runbook 固化恢复顺序。

## Migration Plan

1. 前置：I5–I7.5 全部归档且 `make check` 通过；先在当前分支完成自定义 PostgreSQL 17 镜像/compose/Dockerfile/版本注入与 `0002_create_task_tables.sql`（golang-migrate 追加）基础。
2. 实现任务模块（repository→domain→executor→worker→handler→SSE）并逐步启用；旧接口不变。
3. 运行全量测试、e2e、prod-gate、备份恢复与故障演练；产出报告与汇总报告。
4. 发布：构建带版本镜像 → 迁移前 `pg_dump` 备份与校验 → 应用 golang-migrate migration（校验 schema/扩展/`text_config`）→ 启动新版本 → 健康检查/就绪 → 切流；回滚：回退上一版本镜像（expand schema 兼容）→ 校验健康与数据，必要时按 runbook 前滚/恢复备份点。
5. 本 change 不改既有表语义，可安全回滚到 I7.5 镜像；任务表为 expand 新增，保留不影响旧版本；破坏性清理留到后续版本。

## Test Plan（正面 / 反面 / 对抗 / 补充）

**替身**：fake TaskRepository/TaskExecutor/Clock/Hub（service/worker 单测）、testcontainers-go 自定义 PostgreSQL 17（或 `TEST_DATABASE_URL`）repository 集成、可控阻塞 executor 模拟长任务与取消、故障注入 Python/httptest（超时/5xx/截断）、compose mock 全栈 e2e（含自定义 PG17/models profile 可选/ingestion worker）、Docker 演练脚本；无真实外部网络/密钥/数据。

| 类型 | 场景示例 | 层级与落点 |
|---|---|---|
| 正面 | 提交→完成→结果/事件；幂等重放；取消 pending/running；SSE 实时进度/终态；`after_seq` 续订；重试后成功；版本/health；compose 启动 ready；`make e2e`；prod-gate 通过 | domain/service 单测、repository 集成、httptest、compose e2e |
| 反面 | 非法类型/超大输入/越权 404；队列满 503；非瞬时错误不重试；重试耗尽 failed；迁移失败阻断启动；依赖停服 `/ready` 503；恢复失败中止 | 单测、httptest、迁移测试、故障注入 |
| 对抗 | 幂等键并发/冲突；伪造 principal/越权 subscribe/cancel；后台任务触发审批/副作用工具被拒；非法 after_seq/慢订阅者/并发订阅 race；日志/health/镜像泄露扫描；prod 配置 mock/缺失密钥/默认弱令牌被拒；prod 运行 seed/reset 被拒 | 安全测试、race、prod-gate 负向、扫描断言 |
| 补充 | `go test -race ./...`；杀容器重启 `pgdata` 数据保留/任务恢复；启动恢复过期租约不并发双跑；graceful shutdown 释放任务；`FOR UPDATE SKIP LOCKED` 并发 claim 真实 PostgreSQL 测试；`pg_dump`/`pg_restore` 三库全栈备份恢复；迁移空库/升级/重复/dirty 阻断与索引 `EXPLAIN`；docs-check；全链路回归报告 | 集成、drill 脚本、报告 |

**命令**：`make test`、`make check`（lint + 架构检查 + 单测/契约/集成 + `go test -race ./...` + e2e + test-rag + eval + docs-check + prod-gate（可分离为发布检查，按环境有 Docker 时在主验收执行））、`make e2e`、`make up/down`、演练脚本。**入口/退出**：入口=镜像/compose 可构建、migration 就绪、mock 可用；退出=全命令通过、Requirement/Scenario 追踪 100%、无 blocker/critical、全部演练执行并记录日期/证据、阶段报告与全链路汇总报告完成、`openspec validate --strict` 通过。

**不测项**：K8s/生产云环境部署；真实 TLS/Ingress/Secret Manager（仅文档与代理说明）；多实例分布式任务竞争；长期定时备份/PITR；镜像漏洞扫描工具链（容器基线手工/文档检查）；真实数据恢复演练。

## Documentation Updates（I8）

- 新建/完成：`docs/adr/0004-openspec-and-core-first-roadmap.md`、`docs/runbooks/` 索引补齐（含 `postgres-backup-restore.md` 三库、`embedding-version-switch-rollback.md`、`rag-index-rebuild.md`）并回填“上次演练日期”、`docs/test-reports/YYYY-MM-DD-add-long-task-deploy.md`、`docs/test-reports/YYYY-MM-DD-full-chain-regression-and-drills.md`（全链路回归与演练汇总）。
- 扩展：`docs/contracts.md` + `contracts/sse-events.json`（tasks 事件/进度/错误、`/health` 字段）、`docs/architecture.md`（任务恢复流程、部署拓扑、全栈拓扑）、`docs/operations.md`（部署/发布/回滚/容量/事故处理/演练矩阵/告警阈值/闸门）、`docs/database.md`（tasks 表/租约/索引/保留/三库备份恢复/expand-contract/版本回退）、`docs/environment.md`（最终变量/端口/卷/基础镜像/模型 tag/digest）、`docs/development.md`（全量 make 目标与排障/脚本依赖）、`docs/testing.md`（e2e/演练/prod-gate 命令）、`docs/security.md`（闸门/后台任务边界/R2 凭证边界）、`docs/roadmap.md`、`README.md`、`docs/architecture.md`（全部状态与完成度）。
- `make docs-check` 最终校验：链接、章节、fixtures、报告追踪矩阵与脱敏、runbooks 必备小节、演练矩阵与日期、OpenSpec change 引用。

## Open Questions

- 镜像基础版本（Go/Python/自定义 PostgreSQL 17/Infinity）与 docling worker 模型缓存方式在实现首日验证并锁定 tag/digest，记录于 `environment.md`；如与 design 有差异更新本文件并记录 ADR/环境文档，不影响 spec。
- 任务结果留存/清理策略（`TASK_RETENTION_DAYS`）默认是否开启在实现时按最小风险定（默认仅提供脚本/配置文档，不自动删除）。
