# Design

## Context

- I5–I7 已具备工具/状态/审批/RAG 核心；本 change 补长任务持久化与部署运维闭环，完成核心路线。
- 规范来源：[proposal.md](proposal.md)、`specs/*/spec.md`、[docs/architecture.md](../../../docs/architecture.md)、[docs/contracts.md](../../../docs/contracts.md)。
- 约束：Go gateway 为任务状态唯一写者，Python 无状态计算；单实例部署为最小版（进程内 worker + SQLite 租约），多实例/分布式队列后置；继续复用现有错误码表，不发明新码；合成数据。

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
go/cmd/gateway/main.go                      # composition root 增加 task repository/service/worker/hub 装配与优雅退出
go/internal/gateway/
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
    task_repository.go task_event_repository.go  # SQLite 事务 claim/更新 CAS/事件 seq 分配/恢复扫描；错误翻译；row mapper
go/migrations/gateway/0002_create_task_tables.sql  # tasks、task_events 及索引
go/internal/platform/version/version.go     # Version/Commit 变量（ldflags 注入）与 /health 使用
go/internal/platform/config/logging/middleware/apperror/...  # 扩展任务与版本配置
deploy/docker/
  agent.Dockerfile gateway.Dockerfile toolservice.Dockerfile ragservice.Dockerfile
  compose.yaml                              # dev/test 全栈（mock profile、全部服务、卷、healthcheck、内部网络）
  compose.prod.yaml                         # prod-like overlay：无 mock、仅 gateway 暴露、restart、非 root、资源限制
  .dockerignore (context root)              # 排除 .env/.git/.venv/__pycache__/node_modules/缓存/本地数据
scripts/ops/
  prod-gate.sh backup.sh restore.sh seed-dev-data.sh cleanup-dev-data.sh
  drill-task-crash.sh drill-full-backup-restore.sh
Makefile                                    # up/down/logs/e2e/prod-gate/backup/restore/check 等
```

**Python 侧变更极小**：`api/routers/chat_router.py` 识别 `X-Task-Id`/`X-Task-Mode: background` 请求上下文（由网关内部令牌保护，外部不可伪造）——限制工具集合为 `TASK_ALLOWED_TOOLS`（默认只读幂等工具）、拒绝审批工具（结构化 `FORBIDDEN` 工具结果/错误）、工具调用幂等键带 `task_id` 前缀；继续无状态、无数据库。若通过独立 `task_executor` 调用已有 `/v1/chat` 与 `/v1/rag/reindex` 即可满足，则优先零 Python 改动或仅新增该上下文校验。

**分层规则不变**：handler 薄；worker 属于 service（应用编排），不写 SQL，通过 TaskRepository 端口；domain 纯状态机/重试规则；repository 事务/CAS；composition root 注入 clock/executor/hub/worker 并发度；Python 不改分层边界。

### D2 任务数据模型与状态机（gateway SQLite，`0002_create_task_tables.sql`）

```sql
CREATE TABLE tasks (
  id TEXT PRIMARY KEY,
  principal_id TEXT NOT NULL,
  tenant_id TEXT,
  type TEXT NOT NULL,
  input_json TEXT NOT NULL,
  status TEXT NOT NULL CHECK (status IN ('pending','running','succeeded','failed','cancelled')),
  attempt INTEGER NOT NULL DEFAULT 0,
  max_retries INTEGER NOT NULL DEFAULT 2,
  next_run_at TEXT NOT NULL,
  lease_expires_at TEXT,
  worker_id TEXT,
  cancel_requested INTEGER NOT NULL DEFAULT 0,
  progress_json TEXT,
  result_json TEXT,
  error_code TEXT,
  error_message TEXT,
  idempotency_key TEXT,
  request_hash TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  started_at TEXT,
  finished_at TEXT
);
CREATE UNIQUE INDEX tasks_owner_idem ON tasks (principal_id, idempotency_key) WHERE idempotency_key IS NOT NULL;
CREATE INDEX tasks_claim ON tasks (status, next_run_at);
CREATE INDEX tasks_lease ON tasks (status, lease_expires_at);
CREATE INDEX tasks_owner_list ON tasks (principal_id, created_at DESC);
CREATE TABLE task_events (
  task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
  seq INTEGER NOT NULL,
  event_type TEXT NOT NULL CHECK (event_type IN ('progress','done','error')),
  payload_json TEXT NOT NULL,
  created_at TEXT NOT NULL,
  PRIMARY KEY (task_id, seq)
);
```

- `attempt` 在每次 claim 时自增；最大执行次数 = `max_retries + 1`（`max_retries` 受 `TASK_MAX_RETRIES_LIMIT` 上限约束，客户端默认 `TASK_DEFAULT_MAX_RETRIES=2`）。
- 状态机（domain 纯函数）：`pending → running | cancelled`；`running → succeeded | failed | cancelled | pending`（恢复/停机释放）；终态不再迁移。`cancel_requested` 置位后：pending 立即 cancelled；running 由 worker 观察/取消 context 后写 cancelled；终态取消幂等返回当前状态。
- 事件 `seq` 在事务内取 `COALESCE(MAX(seq),0)+1`（同任务行锁/进程内 per-task 串行化），写 `task_events` 后才发布 hub 通知，保证重放/实时衔接按 seq 有序。`progress_json` 保存最新进度摘要供 GET。
- 事务边界：service 调 repository `WithTx` 完成 claim（`UPDATE ... WHERE id = (SELECT ... WHERE status='pending' AND next_run_at<=now ORDER BY created_at LIMIT 1) AND status='pending' RETURNING ...`）、CAS 终态更新（带 lease/worker 校验防止失去租约的 worker 写结果）、事件追加。
- 保留策略：最小版不自动清理历史任务，提供 `TASK_RETENTION_DAYS` 配置与文档说明（清理脚本仅非 prod 或运维手工），避免无界增长写入 `operations.md`。

### D3 任务 API 与事件契约（增量，最终写入 `docs/contracts.md`）

- `POST /v1/tasks`（认证，`Idempotency-Key` 头可选或 body `idempotency_key`）请求 `{"type":"agent_chat"|"rag_reindex","input":{...},"max_retries?}`：
  - `agent_chat` input：`{"message":"..."}`（可选 `rag_enabled`/`top_k`? 最小仅 `message` 与可选 `"use_rag":bool`）；不创建/写入会话，幂等副作用仅结果本身上报；
  - `rag_reindex` input：`{}`（或 `{"tenant_id"}`，仅管理员/内部可用；普通 principal 提交 `rag_reindex` 返回 `403 FORBIDDEN`）。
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

- Worker pool：启动 `TASK_WORKER_CONCURRENCY`（默认 2）个 goroutine，循环 claim；可配置轮询间隔 `TASK_POLL_INTERVAL`，空闲退避；关闭时停止 claim、取消或等待在途（`SHUTDOWN_TIMEOUT` 内），未完成且非用户取消的任务释放租约回 `pending`（占用一次 attempt，若达上限则 `failed`）。
- 租约/心跳：claim 时写 `worker_id`、`lease_expires_at = now + TASK_LEASE_DURATION`；执行中按 `TASK_LEASE_HEARTBEAT` 续期（事务 CAS `WHERE id=? AND worker_id=? AND status='running'`）；失去租约后的结果写入被 CAS 拒绝（日志 warn，不覆盖新 worker）。
- 恢复扫描：启动时 + 周期（`TASK_RECOVERY_INTERVAL`）扫描 `status='running' AND lease_expires_at <= now`：若 `attempt >= max_retries+1` → `failed`（错误 `UPSTREAM_TIMEOUT`/`SERVICE_UNAVAILABLE` 安全 message，`reason=lease_expired`）；否则重置 `pending`、`next_run_at=now`、清 lease/worker；记录恢复日志/事件（progress step=`recovering`）。
- 重试：`TaskExecutor` 返回错误分类；可重试集合 = `UPSTREAM_TIMEOUT`、`UPSTREAM_UNAVAILABLE`、`RATE_LIMITED`、`SERVICE_UNAVAILABLE`；其他（`INVALID_REQUEST`、`FORBIDDEN`、`CANCELLED`、`TOOL_FAILED` 非瞬时、未知逻辑错误）不重试直接 `failed`。退避 `TASK_RETRY_BASE_DELAY * 2^(attempt-1)` + 抖动，上限 `TASK_RETRY_MAX_DELAY`；`next_run_at` 到点前不 claim；取消优先于重试。
- 取消传播：worker 为每个任务创建可取消 context；取消 API 设置 `cancel_requested` 并通知 hub/信号表（进程内 map task_id→cancel func）；执行中 context cancel 传给 Python HTTP 请求（disconnect），executor 返回取消 → worker CAS 写 `cancelled`；若任务在取消前已成功则成功优先（文档说明）。
- 执行器：
  - `agent_chat`：从 gateway client 调 Python `/v1/chat`（带 `X-Internal-Token`、`X-Request-Id`、`X-Task-Id`、`X-Task-Mode: background`、`Idempotency-Key: task:{task_id}`、Deadline 由 `TASK_TIMEOUT` 设定）；消费 SSE：把 `tool_call`/`approval_required` 等映射为 `progress` 事件（step 名称、不含参数正文），收集最终文本为 `result={"answer": "...", "citations"?}`（RAG 引用若启用），被截断/超长则限制 `TASK_RESULT_MAX_CHARS`；Python 背景模式规则：工具白名单仅 `TASK_ALLOWED_TOOLS`（默认只读幂等工具；禁止审批工具与写操作），违规返回工具错误 `FORBIDDEN`，模型继续或失败；不生成人工审批。
  - `rag_reindex`：仅允许内部/管理员 principal（gateway 校验配置或 `X-Internal-Token` 触发）；调用 Python `/v1/rag/reindex`（携带受控管理员上下文与 tenant），进度至少 started/finished，结果保存统计摘要；天然幂等（同 hash/模型不重复索引）。
- 副作用防重：后台任务禁止有副作用/需审批工具；稳定幂等键 `task:{task_id}` 传给 Python/工具调用（若下游支持）；结果落库 CAS 仅一次；文档明确“恢复重试可能重复执行只读计算，但不会产生未受控副作用”。
- 资源/容量：worker 并发、任务队列长度（`TASK_MAX_PENDING`，超限提交返回 `503 SERVICE_UNAVAILABLE` 带 retryable）、输入/结果大小限制、任务超时；日志/指标低基数（提交/完成/失败/重试/恢复计数，不标 task_id/principal）。

### D5 部署、版本、迁移与生产闸门

- **Dockerfile**：每服务多阶段；Go：`golang:1.2x-alpine` builder（版本在环境文档锁定）→ distroless/alpine 运行（非 root UID、`CGO_ENABLED=0` 纯静态二进制；若 SQLite 驱动需 CGO 则用 builder 编译并拷贝运行时库或改用兼容 alpine；实现首日验证并记录）、`-ldflags "-s -w -X main.version=$VERSION -X main.commit=$GIT_SHA"`；Python：uv 安装到 venv 的 builder → slim runtime 非 root、`PYTHONDONTWRITEBYTECODE`、不拷贝 `.env`/测试/缓存；`HEALTHCHECK` 可由 compose 定义；`.dockerignore` 位于构建上下文根（仓库根或各服务上下文）排除密钥、vcs、venv、缓存、本地 DB/卷、docs 中不必要文件；镜像标签 `cairn/<svc>:<VERSION>-<GIT_SHA>`，仅本地 compat tag `latest` 不作为部署引用。
- **compose.yaml（dev/test）**：服务 `mock`（`profiles: ["mock"]` 或默认但 prod overlay 移除）、`agent`、`gateway`、`toolservice`、`ragservice`、`postgres`（`pgvector/pgvector:pg16` 锁定 tag）；volumes `gateway-data`、`toolservice-data`、`pgdata`；network 内部 `backend`（`internal: true`）+ 仅 gateway 发布端口；healthcheck 指向各自 `/health`/`/ready`（liveness vs readiness 使用 ready 进行依赖判断）；`depends_on: condition: service_healthy`；env 来自 `.env`（示例 `.env.example`，不提交真实值）；`restart: unless-stopped`。
- **compose.prod.yaml（prod-like）**：合并 overlay：`APP_ENV=prod`、不启用 mock、删除 agent/toolservice/ragservice/postgres 宿主端口、强制必填密钥（compose `${VAR:?err}` 语法 fail-fast）、只读根文件系统（可写卷/tmpfs 必要路径）、`cap_drop: ALL`/`no-new-privileges`、资源限制、`logging` json-file 大小轮转（或文档说明）、gateway 仅暴露指定端口（TLS 终止在本项目外由代理负责并说明）。
- **版本**：`version` 包变量由 ldflags 注入（默认 `dev`/`unknown`）；Python 从 env `APP_VERSION`/`GIT_SHA`（构建参数注入镜像）读取；`/health` 返回 `{status:"ok", service, version, commit, environment}`；启动日志与请求日志带 `service/version`；`/ready` 检查依赖并返回各依赖安全状态（如 `{"status":"ready"|"not_ready","checks":{"state_db":"ok","python":"ok"}}`，无 DSN）。
- **兼容治理**：`/v1` 下只做增量字段/新增接口/新 SSE 事件类型；删除字段/改语义/改状态码需 `/v2` 或通过 OpenSpec change 修改 contracts + fixtures + 全量契约回归。契约测试在 `make check` 中阻断破坏。
- **迁移与回滚**：I5–I8 SQLite/Postgres migration 均只追加版本；启动时先备份（脚本或服务启动钩子按规定路径）再执行 migration；migration 失败服务退出非 0/`/ready` 503；遵循 expand-contract：先新增兼容结构（旧版本可忽略），应用发布稳定后再清理旧结构（清理需单独 change/版本）；回滚顺序：回退镜像 → 旧版本可读 expand schema → 如需撤销仅执行经评审的向后兼容回滚脚本，绝不手工改生产数据；细节写入 `operations.md` 与 `database.md`。
- **prod 安全闸门** `scripts/ops/prod-gate.sh`（+ 单测/集成测试覆盖）：检查目标环境配置（`APP_ENV=prod`、禁止 mock、必填 secret 非空非默认弱值、`RAG_ADMIN_PRINCIPALS` 显式、`GATEWAY_METRICS_ENABLED` 受控）；扫描 compose/镜像/`.dockerignore`（没有 `.env` 被打入，运行用户非 root）；启动冒烟校验日志 JSON、错误不含堆栈、敏感标记不出现、`/health` 不含密钥；输出清单，任一失败退出非 0；接入 `make prod-gate` 与发布文档清单，测试中通过/失败用例均覆盖。
- **备份/恢复/清理脚本**（`scripts/ops/`，带 `set -euo pipefail`、路径参数、默认 dry-run 提示、依赖 docker compose/pg_dump/sqlite3 或 Go 小工具）：
  - `backup.sh`：一致性备份 gateway SQLite（`sqlite3 .backup` 或停机拷贝/在线 backup API）、toolservice SQLite、`pg_dump` 自定义/plain；输出目录带 UTC 时间戳与校验（文件存在/非空/pg_dump 退出码），写 manifest（不含密钥）。
  - `restore.sh <backup_dir>`：要求显式确认参数，停止应用服务，恢复文件/psql，保持卷权限，启动并等待 `/ready`，核对计数/检索；恢复失败中止并保留原数据备份提示。
  - `seed-dev-data.sh`/`cleanup-dev-data.sh`：第一步检查 `APP_ENV`（缺失或 `prod` 直接拒绝退出非 0），仅操作合成数据/dev 卷；输出计划并执行；prod 拒绝测试。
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
| 取消 | 任务 `cancelled`；SSE 对已连接订阅者发 `done`? 设计：终态事件用 `done` data.status=`cancelled` 或 `error` code `CANCELLED`；契约固定为 `done` data `{status:"cancelled"}`（取消不是错误） | info，不记 error |
| 迁移失败/依赖未就绪 | 启动退出非 0 / `/ready` 503 `SERVICE_UNAVAILABLE` | error 含安全原因 |
| panic/未知 | `INTERNAL_ERROR` 500/SSE error | 堆栈仅内部日志 |

- 脱敏复用平台 `platform/redaction`；任务 input/result 不写日志全文；日志带 `req_id/task_id（仅内部日志，低基数指标不标）/attempt/version/service`；`/metrics` 只低基数标签。
- **数据演练矩阵**（每个必须有脚本/步骤、预期、实际记录、runbook 与上次演练日期）：migration 空库/重复/失败阻断；SQLite 与 pgvector 全栈备份恢复；杀 gateway 容器/重启数据卷保留与恢复；任务中断恢复/重试上限；幂等提交重放与恢复不重复副作用；依赖故障（Postgres/toolservice/Python 停止）降级与恢复；取消传播；开发数据 seed/reset 仅非 prod；生产安全闸门检查；全链路 e2e。

## Risks / Trade-offs

- [单实例 SQLite 租约非分布式锁] → 明确单实例部署边界与文档；CAS/租约防同实例/重启竞态；多实例列为扩展并注明需要共享队列/锁。
- [任务恢复可能重复只读计算] → 限制后台工具为只读幂等、稳定幂等键、结果 CAS 一次写；副作用工具需扩展审批/任务编排（不在核心）。
- [compose prod-like 非真正生产平台] → 文档明确 K8s/Secret Manager/TLS/监控为后置；prod 闸门覆盖本项目可控的安全底线。
- [脚本依赖宿主工具（sqlite3/pg_dump）] → 固定通过 docker 容器内执行或明确前置并在 development/environment 文档列出；缺失时报错清晰。
- [演练/文档工作量大] → 模板+脚本化+docs-check；每项演练一次跑通并记录，不堆叠未执行步骤。
- [镜像/基础版本漂移] → 实现首日锁定精确 tag/digest 并记录在 environment.md；定期更新作为维护项。
- [后台任务审批缺失] → 明确策略拒绝审批工具并在测试与文档说明，避免绕过人工审批的安全退化。

## Migration Plan

1. 前置：I5–I7 全部归档且 `make check` 通过；先在当前分支完成 compose/Dockerfile/版本注入与 `0002_create_task_tables.sql` migration 基础。
2. 实现任务模块（repository→domain→executor→worker→handler→SSE）并逐步启用；旧接口不变。
3. 运行全量测试、e2e、prod-gate、备份恢复与故障演练；产出报告与汇总报告。
4. 发布：构建带版本镜像 → 迁移前备份 → 应用 migration → 启动新版本 → 健康检查 → 切流；回滚：回退上一版本镜像（expand schema 兼容）→ 校验健康与数据。
5. 本 change 不改既有表语义，可安全回滚到 I7 镜像；任务表保留不影响旧版本。

## Test Plan（正面 / 反面 / 对抗 / 补充）

**替身**：fake TaskRepository/TaskExecutor/Clock/Hub（service/worker 单测）、临时 SQLite（repository 集成）、可控阻塞 executor 模拟长任务与取消、故障注入 Python/httptest（超时/5xx/截断）、compose mock 全栈 e2e、Docker 演练脚本；无真实外部网络/密钥/数据。

| 类型 | 场景示例 | 层级与落点 |
|---|---|---|
| 正面 | 提交→完成→结果/事件；幂等重放；取消 pending/running；SSE 实时进度/终态；`after_seq` 续订；重试后成功；版本/health；compose 启动 ready；`make e2e`；prod-gate 通过 | domain/service 单测、repository 集成、httptest、compose e2e |
| 反面 | 非法类型/超大输入/越权 404；队列满 503；非瞬时错误不重试；重试耗尽 failed；迁移失败阻断启动；依赖停服 `/ready` 503；恢复失败中止 | 单测、httptest、迁移测试、故障注入 |
| 对抗 | 幂等键并发/冲突；伪造 principal/越权 subscribe/cancel；后台任务触发审批/副作用工具被拒；非法 after_seq/慢订阅者/并发订阅 race；日志/health/镜像泄露扫描；prod 配置 mock/缺失密钥/默认弱令牌被拒；prod 运行 seed/reset 被拒 | 安全测试、race、prod-gate 负向、扫描断言 |
| 补充 | `go test -race ./...`；杀容器重启数据保留/任务恢复；启动恢复过期租约不并发双跑；graceful shutdown 释放任务；全栈备份恢复；重复 migration；docs-check；全链路回归报告 | 集成、drill 脚本、报告 |

**命令**：`make test`、`make check`（lint + 架构检查 + 单测/契约/集成 + `go test -race ./...` + e2e + test-rag + eval + docs-check + prod-gate（可分离为发布检查，按环境有 Docker 时在主验收执行））、`make e2e`、`make up/down`、演练脚本。**入口/退出**：入口=镜像/compose 可构建、migration 就绪、mock 可用；退出=全命令通过、Requirement/Scenario 追踪 100%、无 blocker/critical、全部演练执行并记录日期/证据、阶段报告与全链路汇总报告完成、`openspec validate --strict` 通过。

**不测项**：K8s/生产云环境部署；真实 TLS/Ingress/Secret Manager（仅文档与代理说明）；多实例分布式任务竞争；长期定时备份/PITR；镜像漏洞扫描工具链（容器基线手工/文档检查）；真实数据恢复演练。

## Documentation Updates（I8）

- 新建/完成：`docs/adr/0004-openspec-and-core-first-roadmap.md`、`docs/runbooks/` 索引补齐并回填“上次演练日期”、`docs/test-reports/YYYY-MM-DD-add-long-task-deploy.md`、`docs/test-reports/YYYY-MM-DD-full-chain-regression-and-drills.md`（全链路回归与演练汇总）。
- 扩展：`docs/contracts.md` + `contracts/sse-events.json`（tasks 事件/进度/错误、`/health` 字段）、`docs/architecture.md`（任务恢复流程、部署拓扑）、`docs/operations.md`（部署/发布/回滚/容量/事故处理/演练矩阵/闸门）、`docs/database.md`（tasks 表/保留/备份恢复/expand-contract）、`docs/environment.md`（最终变量/端口/卷/基础镜像版本）、`docs/development.md`（全量 make 目标与排障/脚本依赖）、`docs/testing.md`（e2e/演练/prod-gate 命令）、`docs/security.md`（闸门/后台任务边界）、`docs/roadmap.md`、`README.md`、`docs/architecture.md`（全部状态与完成度）。
- `make docs-check` 最终校验：链接、章节、fixtures、报告追踪矩阵与脱敏、runbooks 必备小节、演练矩阵与日期、OpenSpec change 引用。

## Open Questions

- 镜像基础版本/是否可用 distroless 与 SQLite CGO 驱动兼容性在实现首日验证并锁定；如与 design 有差异更新本文件并记录 ADR/环境文档，不影响 spec。
- 任务结果留存/清理策略（`TASK_RETENTION_DAYS`）默认是否开启在实现时按最小风险定（默认仅提供脚本/配置文档，不自动删除）。
