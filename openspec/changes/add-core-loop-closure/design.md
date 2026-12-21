# Design

## Context

- I4 提供 `POST /v1/chat` 无状态流式对话；I5 提供分层基线、统一错误、并发工具与 Go toolservice。本 change 在其上补齐会话状态、上下文/输出护栏、审批暂停恢复、流式可靠性与最小观测/评测。
- 规范来源：[proposal.md](proposal.md)、`specs/*/spec.md`、[docs/architecture.md](../../../docs/architecture.md)、[docs/contracts.md](../../../docs/contracts.md)、[docs/database.md](../../../docs/database.md)、[ADR 0000](../../../docs/adr/0000-tech-stack.md)。
- 约束：Go 为状态唯一写者，Python 不直连数据库；gateway 独占 `cairn_gateway` 数据库与迁移目录，禁止跨服务 SQL；保持 I4/I5 契约兼容；核心最小版；合成数据与 mock 可确定性测试。

## Goals / Non-Goals

**Goals**

- 会话/消息/审批/审计/幂等持久化与重启恢复，消息状态机和 `seq` 顺序可靠。
- 上下文预算、token/费用、输出契约、预算护栏在领域层可单测。
- 审批暂停/恢复安全（归属、一次性、过期、不可篡改参数）。
- SSE 心跳/空闲超时/截断检测/终态唯一/断开取消。
- principal 透传、内部鉴权、脱敏、trace、`/metrics`、固定评测与 `make eval`。
- 测试报告、runbook（崩溃恢复/幂等重放）、文档更新。

**Non-Goals**

- 不做多级审批/策略引擎/动态 RBAC/多租户完整隔离（仅最小 principal+工具/会话归属）、不做分布式 session/lock、不做 Redis 存储。
- 不做真实 OTel/Langfuse/Prometheus/Grafana 部署，仅最小文本指标与结构化日志。
- 不做 LLM-as-judge 评测，评测固定 mock 断言。
- 不改 I5 工具编排语义；不接 RAG（I7）、长任务队列（I8）。

## Decisions

### D1 目录与分层映射（I6 增量）

**Go（gateway 成为状态宿主与编排者）**

```text
go/cmd/gateway/main.go                     # 进程入口：flags/信号/退出码
go/internal/apps/gateway/
  app/                                     # composition root：Viper 配置→logger→PostgreSQL 17 连接池→schema/扩展校验→repositories(GORM)→agent client→services→handlers
  config/                                  # gateway 配置聚合与校验
  router/                                  # gin.New、固定全局中间件顺序、health/ready 路由与路由组注册
go/internal/modules/conversation/
  handler/
    session_handler.go chat_handler.go approval_handler.go handoff_handler.go metrics_handler.go
    session_dto.go chat_dto.go approval_dto.go handoff_dto.go
  service/
    chat_service.go          # 外部会话消息回合：鉴权归属→回合锁→幂等→组装历史→调 agent→消费 SSE→持久化/取消/trace
    approval_service.go      # 创建/查询/决策审批、过期判定、触发续跑编排
    handoff_service.go       # 转人工创建/查询/操作员回复/取消、会话暂停/恢复、CAS 与审计
    session_service.go       # 会话创建/查询/消息查询
  domain/
    session.go               # Session 实体与状态迁移规则
    message.go               # Message/MessageStatus 值对象与状态迁移规则
    approval.go              # Approval/状态机/过期与一次性规则
    handoff.go               # Handoff/状态机/CAS 规则
    session_policy.go        # 会话归属、幂等、预算元数据等纯规则
    errors.go ports.go       # 领域错误；SessionRepository/MessageRepository/ApprovalRepository/AuditRecorder/IdempotencyRepository/HandoffRepository/AgentClient 端口
  repository/
    session_repository.go message_repository.go message_event_repository.go
    approval_repository.go handoff_repository.go idempotency_repository.go
    transaction.go mappers.go  # WithinTransaction/FromContext（GORM 事务）、row↔domain、PostgreSQL SQLSTATE/GORM ErrRecordNotFound→领域错误
  client/agent_client.go    # 调 agent /v1/chat（流式）、携带内部令牌/principal/deadline/idempotency，翻译错误
  # 鉴权适配在 modules/identity/handler；通用中间件（含 internal guard、metrics/trace 注入）在 platform/middleware；路由组注册在 apps/gateway/router
go/internal/modules/audit/
  domain/                                 # 审计记录值对象与审计存储端口
  repository/audit_repository.go          # audit_events 参数化写入/查询（仅本 repository 操作该表）
  adapter/audit_recorder.go               # 实现 modules/conversation domain 的 AuditRecorder 端口，转发到本模块 repository
go/migrations/gateway/
  0001_create_state_tables.sql  # gateway 专属迁移：sessions/messages/message_events/approvals/handoffs/idempotency_keys/audit_events（UUIDv7/TIMESTAMPTZ/JSONB/索引/约束；audit_events 表归 modules/audit）
  0002_create_task_tables.sql   # 由 add-long-task-deploy 追加，不修改 0001
go/internal/platform/
  metrics/                   # 轻量计数器/直方图（atomic/mutex，避免新依赖或最小依赖），供 service/handler 记录与 /metrics 暴露
  redaction/                 # 统一脱敏 helper（错误/日志/响应）
```

**Python（无状态计算服务，由网关传入历史与审批决策）**

```text
python/src/cairn/
  api/routers/chat_router.py   # 既有流式入口；新增 internal 令牌校验与 history/approval 输入（结构见 D3）
  api/routers/health_router.py # 既有
  api/middleware.py            # 内部令牌、principal 头只读解析、trace 字段
  services/chat_service.py     # 编排：裁剪上下文→构建 prompt→循环(GET approvals)→预算/输出校验→流事件（seq 由网关统一重编）
  services/tool_execution_service.py # I5 并发/重试；扩展审批判定钩子（需要审批时不执行，产出 approval request）
  domain/agent/
    context_budget.py          # token 估算、裁剪/摘要选择规则（纯函数）
    prompt_contract.py         # system prompt 加载、输出/工具参数 schema 校验、不可信数据标记
    guardrails.py              # 预算计算、费用估算、终止原因
    policy.py                  # 工具风险/审批策略判定
  domain/ports.py              # 扩展 SummaryClient?（最小：本地提取式摘要，无额外模型调用）
  infrastructure/
    config/settings.py         # 新增 I6 配置校验
    observability/logging.py redaction.py  # Python 侧最小计数日志（指标由网关统一暴露，Python 关键请求也写日志）
    llm/mock_client.py         # mock 支持脚本化：畸形输出、多工具、审批触发、慢流（dev/test only）
  eval/
    cases/core_loop_cases.json # 合成评测用例
    runner.py                  # make eval 入口（通过 HTTP 或进程内调用 mock 栈，断言并输出报告）
python/tests/{unit,integration,contract,e2e,fakes}/
```

**层规则不变**：handler → service → domain ← repository/infra；Python domain 不 import fastapi/httpx；repository SQL 仅在 repository；composition root 注入。`import-linter` 契约新增检查 `services` 不 import `api`，`domain` 不 import `infrastructure/services/api`。

### D2 数据模型（gateway PostgreSQL 17，`0001_create_state_tables.sql`）

- gateway 独占数据库 `cairn_gateway`（cairn-gateway 迁移目录 `go/migrations/gateway/` 与专属迁移/运行时角色；运行时角色无 DDL 权限）；GORM v2 是唯一业务 SQL/事务 API：常规 CRUD 用模型，涉及 `SELECT ... FOR UPDATE`、自增序号分配、CAS 与批量查询在同一 GORM 事务内用参数化 Raw/Exec/Clauses；pgx 仅平台驱动/连接池细节；生产禁止 `AutoMigrate`，DDL 只存在于 golang-migrate 版本化迁移文件中。
- 标识与类型约定：应用生成 UUIDv7 主键（`id UUID PRIMARY KEY`）；时间一律 `TIMESTAMPTZ` 存 UTC，JSON 字段使用 `JSONB` 并约束明确 schema；字符串长度/状态枚举用 `CHECK` 约束；所有唯一约束与查询索引以 `tenant_id`/`principal_id`/`session_id` 为前缀。所有 SQL 接收 `ctx` 并受请求 deadline/statement_timeout 约束。
- `sessions(id UUID PK, tenant_id TEXT NOT NULL DEFAULT 'default', principal_id TEXT NOT NULL, title TEXT, summary TEXT, summary_until_seq BIGINT, total_input_tokens BIGINT NOT NULL DEFAULT 0, total_output_tokens BIGINT NOT NULL DEFAULT 0, total_cost_micros BIGINT NOT NULL DEFAULT 0, created_at TIMESTAMPTZ NOT NULL, updated_at TIMESTAMPTZ NOT NULL, status TEXT NOT NULL DEFAULT 'active' CHECK(status IN ('active','paused')))`；索引 `idx_sessions_principal_updated (principal_id, updated_at DESC)`。`sessions` 行兼作回合互斥锁对象：回合开始时短事务 `SELECT ... FOR UPDATE` 更新状态/分配序号，不在 DB 事务内持有长流。
- `messages(id UUID PK, tenant_id TEXT NOT NULL DEFAULT 'default', session_id UUID NOT NULL REFERENCES sessions(id), seq BIGINT NOT NULL, role TEXT NOT NULL CHECK(role IN ('user','assistant','tool','system','operator')), content TEXT NOT NULL, status TEXT NOT NULL CHECK(status IN ('streaming','done','cancelled','error')), finish_reason TEXT, error_code TEXT, usage_json JSONB, metadata_json JSONB, created_at TIMESTAMPTZ NOT NULL, updated_at TIMESTAMPTZ NOT NULL)`；`CONSTRAINT uq_messages_session_seq UNIQUE(session_id, seq)`；索引 `idx_messages_session_seq (session_id, seq)`；部分唯一索引 `uq_messages_session_streaming ON messages(session_id) WHERE status='streaming'` 保证同一会话最多一条进行中助手消息（跨实例/重启兜底，进程内仍有 per-session mutex）。用户消息 `status='done'`；助手消息开始时 `streaming`；操作员人工回复 role=`operator`、`status='done'`。
- `handoffs(id UUID PK, tenant_id TEXT NOT NULL DEFAULT 'default', session_id UUID NOT NULL REFERENCES sessions(id), principal_id TEXT NOT NULL, reason TEXT NOT NULL, status TEXT NOT NULL CHECK(status IN ('pending','resolved','cancelled')), created_message_id UUID, reply_message_id UUID, resolved_by TEXT, created_at TIMESTAMPTZ NOT NULL, updated_at TIMESTAMPTZ NOT NULL, resolved_at TIMESTAMPTZ)`；索引 `idx_handoffs_session_status (session_id, status)`；部分唯一索引 `uq_handoffs_session_pending ON handoffs(session_id) WHERE status='pending'`。`sessions.status='paused'` 当且仅当存在 pending handoff。
- `message_events(id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY, tenant_id TEXT NOT NULL DEFAULT 'default', message_id UUID NOT NULL REFERENCES messages(id), session_id UUID NOT NULL, seq BIGINT NOT NULL, event_type TEXT NOT NULL, payload_json JSONB NOT NULL, created_at TIMESTAMPTZ NOT NULL)`；`CONSTRAINT uq_message_events_session_seq UNIQUE(session_id, seq)`；索引 `idx_message_events_message_seq (message_id, seq)`。`seq` 为会话级单调序号：在锁定 `sessions` 行的短事务中读取/更新 `next_seq`（或 `SELECT max(seq)+1` 经同一锁串行化）后分配，SSE 客户端事件使用同一序号；序号分配与事件落库原子提交。
- `approvals(id UUID PK, tenant_id TEXT NOT NULL DEFAULT 'default', session_id UUID NOT NULL REFERENCES sessions(id), message_id UUID NOT NULL, principal_id TEXT NOT NULL, tool_call_json JSONB NOT NULL, args_digest TEXT NOT NULL, tool_name TEXT NOT NULL, status TEXT NOT NULL CHECK(status IN ('pending','approved','rejected','expired','failed','completed')), token_hash TEXT NOT NULL, expires_at TIMESTAMPTZ NOT NULL, decision TEXT, decided_by TEXT, decided_at TIMESTAMPTZ, result_json JSONB, created_at TIMESTAMPTZ NOT NULL, updated_at TIMESTAMPTZ NOT NULL)`；索引 `idx_approvals_session_status (session_id, status)`、`idx_approvals_expires (expires_at) WHERE status='pending'`。审批决策用条件更新 CAS（`UPDATE ... WHERE id=$1 AND status='pending' AND expires_at > now() RETURNING ...`），并发双决策只有一个成功。审批令牌为随机高熵值只返回客户端一次，DB 存 hash。
- `idempotency_keys(key TEXT NOT NULL, scope TEXT NOT NULL, tenant_id TEXT NOT NULL DEFAULT 'default', request_hash TEXT NOT NULL, response_json JSONB, status_code INTEGER NOT NULL DEFAULT 0, created_at TIMESTAMPTZ NOT NULL, expires_at TIMESTAMPTZ NOT NULL, PRIMARY KEY(key, scope, tenant_id))`；索引 `idx_idempotency_expires (expires_at)` 供过期清理；占位状态 `status_code=0` 支持同 key 并发请求冲突/接管，响应完成后回填（与 toolservice 语义一致）。
- `audit_events(id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY, tenant_id TEXT NOT NULL DEFAULT 'default', req_id TEXT, session_id UUID, principal_id TEXT, event_type TEXT NOT NULL, payload_digest TEXT, detail_json JSONB, created_at TIMESTAMPTZ NOT NULL)`；索引 `idx_audit_events_session_created (session_id, created_at DESC)`、`idx_audit_events_req (req_id)`；仅追加写入（应用角色无 UPDATE/DELETE 授权或由约束/审计测试保证）。
- 时间统一 UTC ISO-8601（`clock` 注入）；JSONB 字段使用稳定序列化；参数/内容入库前按内容策略脱敏（审计只存摘要/脱敏字段，消息内容为业务数据不脱敏但日志/trace 不输出全文）。
- 迁移：`go/migrations/gateway/0001_create_state_tables.sql` 由 golang-migrate + embed 执行，版本记录在 `schema_migrations`；迁移文件合并后不可修改、向前追加、expand-contract 兼容 N-1；大表索引按需 `CREATE INDEX CONCURRENTLY`（独立无事务迁移步骤）。服务启动前校验 schema 版本与必需扩展（`vector`、`pg_textsearch`），不兼容或 dirty 状态 fail-fast；`/ready` 返回安全状态且不暴露 DSN/密钥；备份恢复使用匹配主版本的 `pg_dump`/`pg_restore`（见 runbook）。

### D3 接口与流契约（增量，最终写入 `docs/contracts.md`）

- 认证：网关 `Authorization: Bearer <API_KEY>`；配置 `GATEWAY_API_KEYS` 映射到 principal（dev/test 可用固定开发 key 与 `dev-user`；prod 必须配置，缺失 fail-fast）。网关覆盖外部传入的 `X-Principal-Id`/`X-Tenant-Id`。网关→agent/toolservice 携带 `X-Internal-Token`（配置共享 secret，prod 必填），Python 对非健康检查接口校验内部令牌；网关是唯一应被外部暴露的入口（compose 中 agent/toolservice 不映射宿主端口或仅 dev 映射并校验）。
- **会话**
  - `POST /v1/sessions` → `201 {"session_id","principal_id","created_at"}`（幂等可带 `Idempotency-Key`）。
  - `GET /v1/sessions/{id}` → 会话元数据（principal 校验）。
  - `GET /v1/sessions/{id}/messages?after_seq=` → `{"messages":[{id,seq,role,content,status,error_code,finish_reason,usage,created_at}]}` 按 `seq` 升序。
  - `POST /v1/sessions/{id}/messages`（`Accept: text/event-stream`，body `{"content":"..."}`，头 `Idempotency-Key`、`X-Deadline`）→ SSE 流。配置 `?stream=false` 可返回 JSON 完成结果（便于测试/客户端）；默认流式。
- **审批**
  - 审批事件 `event: approval_required`，`data: {approval_id, token, tool_call:{id,name,arguments_summary}, expires_at, seq, request_id}`；随后本轮流以 `done` 结束（`finish_reason:"awaiting_approval"`），助手消息 `status:"done"` 且 `metadata.awaiting_approval=true`，待审批记录独立存在。
  - `GET /v1/sessions/{id}/approvals?status=pending` → 当前 principal 的未过期待审批列表。
  - `POST /v1/sessions/{id}/approvals/{approval_id}` body `{"decision":"approve"|"reject","token":"..."}`（可选 `Idempotency-Key`）→ 成功决策返回续流 SSE（`delta`/`tool_call`/`done`/`error`，`seq` 接续会话）；`?stream=false` 返回 JSON。重复相同决策按幂等返回/`409`；过期、已决策、错误 token、非所属 principal 分别 `409`/`403`/`404`。
  - 网关将决策与持久化的 `tool_call_json` 传给 agent 续跑：外部请求中的工具参数一律忽略；agent 无状态地以网关传入的 `history + pending tool_call + decision` 继续循环；工具实际执行由 Python `ToolExecutionService` 经 toolservice 完成，复用 I5 幂等键（由 tool_call id/审批 ID 派生并保存在审批记录）防重复副作用。
- **Python 内部请求**（网关→agent，保持 I4 `/v1/chat` 字段向后兼容，新增可选字段）：
  - 请求可包含 `messages`（网关裁剪候选历史，不含超大全文策略由网关限制）、`session_summary`、`principal_id`、`session_id`、`approval_decisions`（`[{tool_call_id, decision}]`）、`config_overrides?`；I4 客户端 `{"message": "..."}` 仍可用（网关/无状态模式内部构造单条历史）。
  - Python SSE 事件沿用 I4 `delta/tool_call/done/error`，新增 `heartbeat`、`approval_required`、`usage`（可并入 `done` 的 `data.usage`，契约固定为 `done` 内字段 + 可选 `usage` 事件；本设计选择 `done` 的 `data.usage`），`seq` 由网关按会话统一分配并写入所有转发事件和持久化事件；Python 不持会话状态，不依赖 DB。
- **转人工（handoff）**：`POST /v1/sessions/{id}/handoff` body `{"reason":"..."}`（所属 principal）或 Python 在模型调用受控 `request_handoff({"reason"})` 工具时发出内部 `handoff_required` 事件；网关在会话锁内持久化 pending handoff、置 `sessions.status='paused'`，转发 SSE `event: handoff_required` data `{handoff_id, reason, session_id, seq, request_id}` 后以 `done`（`finish_reason:"awaiting_human"`）结束回合；暂停期间普通消息回合返回 `409 CONFLICT`（回复/取消/查询除外）。`GET /v1/sessions/{id}/handoffs/{handoff_id}`（所属 principal 或操作员）查询；`POST /v1/sessions/{id}/handoffs/{handoff_id}/reply` body `{"message":"..."}` 仅 `HANDOFF_OPERATOR_PRINCIPALS`（dev/test 默认 `dev-operator`，prod 必须显式配置）可调用，事务 CAS `pending→resolved`、追加 `operator` 消息（新 `seq`）、`sessions.status='active'`，返回 `200 {handoff_id,status:"resolved",message_id,seq}`；`POST /v1/sessions/{id}/handoffs/{handoff_id}/cancel` 仅所属 principal 可调用，CAS `pending→cancelled` 并恢复 `active`；并发重复回复/取消 CAS 仅一个成功，其余 `409 CONFLICT`；审计记录创建/回复/取消/操作者，日志脱敏原因与回复内容；重启保留 pending 与会话暂停状态，不自动恢复。
- **指标**：`GET /metrics`（gateway，无需外部认证但 prod 仅内网/只读或在 `GATEWAY_METRICS_ENABLED` 控制；输出文本格式 `cairn_requests_total{service,route,status,error_code}`、`cairn_request_duration_seconds`、`cairn_stream_first_event_seconds`、`cairn_tool_calls_total{tool,status}`、`cairn_approvals_total{decision,status}`）。禁用高基数标签。
- **响应/事件**：错误 envelope 不变；`approval_required`、`heartbeat` 字段回填 `contracts/sse-events.json`。

### D4 Python 环节要点

- **上下文预算**：`estimate_tokens(text)` 用可替换估算器（如 `len(chars)/4` + 消息开销，保留接口供真实 tokenizer 替换，文档注明估算）；`ContextBudget.fit(history, summary, system, current, budget)` 返回裁剪后消息 + 可选新摘要。摘要采用确定性提取式（取旧消息关键句/角色+短摘要并标记 `[summary]`）最小版，避免额外模型调用与费用；接口 `SummaryStrategy` 便于后置 LLM 摘要。被裁剪/摘要产生 trace 事件 `context_trimmed`（仅计数与 token，不含全文）。
- **Prompt/输出契约**：`prompts/system.md`（或配置路径，dev/test 默认内嵌、prod 可挂载）加载 system prompt；不可信工具结果用既有标记；最终回答支持两种模式：普通文本或配置的 JSON 输出 schema（`RESPONSE_SCHEMA_PATH`），校验在 `prompt_contract.py`；校验失败收集错误后调用一次“修复提示”（受剩余轮次/预算限制），仍失败返回 `UPSTREAM_UNAVAILABLE`/`INTERNAL_ERROR`? 更合理：模型输出不符合契约属于上游响应无效，映射为 `UPSTREAM_UNAVAILABLE`（retryable=false）或新增? 错误码表无 output_invalid；选择 `INTERNAL_ERROR`? 契约里 `UPSTREAM_UNAVAILABLE` 502 retryable true 不太准。设计决定：输出契约失败在有限修复后返回 `UPSTREAM_UNAVAILABLE`（视为模型上游异常，message 安全说明“模型响应格式无效”，retryable=true 允许客户端重试）；不新增错误码以保持 fixture 稳定。畸形工具参数则拒绝该工具调用并回填结构化工具错误（循环可继续/终止于上限）。
- **预算/费用**：`Usage{input_tokens, output_tokens, cost_micros}`；价格表配置 `LLM_PRICE_INPUT_PER_1K_MICROS/LLM_PRICE_OUTPUT_PER_1K_MICROS`（mock 默认 0 或测试值）；循环每次模型调用前检查剩余预算（`MAX_COST_MICROS_PER_TURN`、`MAX_OUTPUT_TOKENS_PER_TURN`、`MAX_ROUNDS` 等），超限抛 `BudgetExceeded` → `BUDGET_EXCEEDED` 422 并保留已输出内容/用量；mock/上游缺失用量按字符估算并标记 `estimated=true`；负值/非数值视为无效，使用估算且记录安全事件。
- **审批策略**：`policy.py` 工具级配置 `TOOL_APPROVAL_REQUIRED`（逗号分隔工具名或风险标签）；命中且尚未有对应决策时，`ToolExecutionService` 不执行，产出 `PendingApproval` 事件并停止该轮；工具白名单/参数校验仍在 I5 流内；网关持久化审批并结束流。续跑时 Python 收到 `approval_decisions`：`approve` 跳过审批直接执行该 tool_call（复用 idempotency key）；`reject` 回填结构化工具结果 `{"error":{"code":"FORBIDDEN","message":"tool call rejected by user"}}` 继续循环（同样计入工具调用上限）。
- **流工具**：Python 生成器支持 `heartbeat_interval`（由网关主要负责心跳；本地开发直连 Python 时也发心跳），区分 `CancelledError` 与错误；网关是最终 `seq` 与心跳的权威发送者，避免双重心跳两套 seq 冲突（设计决定：Python 心跳在网关消费时可被过滤/忽略，网关按空闲计时生成自己的 `heartbeat` 并分配 `seq`）。

### D5 网关编排与审批恢复细节

- `ChatService.StartTurn(req)`：
  1. 认证 principal、校验会话归属；
  2. 幂等检查（key+scope=`session:{id}:message`，请求体哈希）→ 重放直接返回已存结果（流式重放：返回已持久化事件副本/完成 JSON，不重新调模型）；
  3. 获取 per-session 锁（进程内 keyed mutex + DB 校验存在 `streaming` 消息），失败 `409 CONFLICT`；
  4. 持久化 user 消息（分配 seq），创建 assistant 占位消息 `streaming`；
  5. 读取历史（含 summary）、调用 Python 流式客户端（携带 deadline/int/token/principal）；
  6. 消费事件：给每个事件分配会话 `seq` 并持久化 `message_events`；转发 `delta/tool_call` 等；空闲计时器独立 goroutine 产生 `heartbeat`（并发写 SSE 需加锁/单 goroutine 事件循环，设计为 channel + 单 writer 协程保证顺序与 flush）；上游 `approval_required` 时持久化审批（token 生成/哈希）并转发；
  7. `done` → 更新助手消息 `done`、用量/summary（若上游返回）、审计、释放锁、写幂等结果；`error`/截断/取消 → 对应状态落库；取消传播 context cancel；
  8. 返回前 flush 终态，释放资源。流式端点响应头 `Content-Type: text/event-stream`、`Cache-Control: no-cache`、`X-Accel-Buffering: no`。
- `ApprovalService.Decide(...)`：校验归属、状态 `pending`、未过期、token 哈希匹配；在事务中 CAS 更新 `pending→approved/rejected`（防并发双决策，只有一个成功，其余 409）；`approve` 加同一会话锁并创建新的续流回合（复用或新建助手消息/事件 seq 续接；新 round 追加在会话 `seq` 上），把 `approval_decisions` 与持久化 tool_call 传给 Python；工具执行结果写审计与 `result_json`，审批状态 `completed`/`failed`。
- **过期**：查询与决策时惰性判断 `expires_at <= now` → 标记 `expired`/返回冲突；后台定时清理器（可配置间隔）清理过期 pending；重启恢复不自动执行任何 pending 审批。
- **崩溃恢复**：启动时把残留 `streaming` 消息标记 `cancelled`（reason `service_restart`），其对应 running 幂等记录标记失败/可重放语义；已提交 `done` 消息不受影响；重启后 `approval` pending 保留。
- **指标与 trace**：service 在关键步骤记录 `trace` 日志/可选 `message_events` 类型 `trace`（避免存敏感全文）；metrics 在 middleware/service 低基数计数；`/metrics` 输出当前进程指标，重启归零属最小版限制（文档说明）。
- **脱敏**：`platform/redaction`（Go）与 `infrastructure/observability/redaction.py`（Python）共享模式清单：`sk-[A-Za-z0-9_-]+`、`Bearer\s+\S+`、`password|secret|token|api[_-]?key` 字段、邮箱/手机号模式、测试 secret 标记；日志/审计/trace/错误 message 入库前处理；模型输出检查复用同一 helper + 内部提示词片段检测（system prompt 首 40 字符指纹/标记），命中则掩码并写安全审计。规则保持简单可测，不宣称完备 DLP。

### D6 错误映射与日志脱敏点

| 场景 | 领域/应用错误 | HTTP/SSE | 日志/审计 |
|---|---|---|---|
| 未认证/内部令牌错 | Unauthorized | 401 | `error`（不记令牌） |
| 非本人会话/审批 | Forbidden/NotFound | 403/404 | `error` |
| 会话忙/幂等冲突/审批已决策或过期 | Conflict | 409 | `error` |
| 预算/费用/token 超限（含上下文无法容纳） | BudgetExceeded | 422 `BUDGET_EXCEEDED` | `error` |
| 输出契约校验失败（重试后） | UpstreamUnavailable | 502 `UPSTREAM_UNAVAILABLE` | `error` + 响应安全 message |
| 空闲/deadline/上游超时 | UpstreamTimeout | 504（流前）/SSE `error`（流中） | `error` |
| 客户端断开/取消 | Cancelled | 499 语义；流中不写错误事件 | `stream_end`（status cancelled，非 error 级） |
| Python 上游不可用/截断 | UpstreamUnavailable | 502/SSE `error` | `upstream_end`/`error` |
| PostgreSQL 连接/超时/死锁或约束冲突 | ServiceUnavailable/Conflict/NotFound | 503/409/404 | `error` 含 cause/SQLSTATE（不含 SQL 与参数） |
| 未知异常/panic | Internal | 500（流前）/SSE `error`（流中） | `error` 含堆栈仅内部日志 |

- 取消不记 error 级；对外 message 统一安全文案；内部日志携带 cause 与 `req_id`/`session_id`/`approval_id`；不记录 prompt/回答全文与密钥。req_id 沿用/透传；每个跨服务调用带 `X-Request-Id`。

### D7 环境与生产安全闸门（I6）

- 新增 env（最终写入根 `.env.example` 与 `docs/environment.md`，键名/默认值/必填/密钥标记齐全；Go 通过 Viper `viper.New()` + 显式 `BindEnv` 加载）：`GATEWAY_DATABASE_URL`(secret，PostgreSQL 17 DSN，指向 `cairn_gateway` 或 gateway 角色)、`GATEWAY_API_KEYS`(secret)、`INTERNAL_TOKEN`(secret，Go/Python/toolservice 共享)、`SESSION_LOCK_TIMEOUT`、`HEARTBEAT_INTERVAL`、`STREAM_IDLE_TIMEOUT`、`CONTEXT_TOKEN_BUDGET`、`MAX_OUTPUT_TOKENS_PER_TURN`、`MAX_COST_MICROS_PER_TURN`、`LLM_PRICE_INPUT_PER_1K_MICROS`、`LLM_PRICE_OUTPUT_PER_1K_MICROS`、`TOOL_APPROVAL_REQUIRED`、`APPROVAL_TTL`、`APPROVAL_CLEANUP_INTERVAL`、`HANDOFF_OPERATOR_PRINCIPALS`、`RESPONSE_SCHEMA_PATH`、`SYSTEM_PROMPT_PATH`、`GATEWAY_METRICS_ENABLED`、`EVAL_CASES_DIR`；继承 I5 `APP_ENV`/连接池/超时等。
- `APP_ENV=prod`：必须配置 `GATEWAY_API_KEYS`、`INTERNAL_TOKEN`（非默认弱值）、`LLM_MODE=openai`；`GATEWAY_METRICS_ENABLED` 默认关闭或仅内网；`/metrics` 不暴露敏感标签；`/v1/sessions` 等只允许认证通过；日志 JSON；错误响应无堆栈；PostgreSQL 17 持久化（连接池/超时/迁移角色隔离）；容器非 root；`/ready` 检查 PostgreSQL 连接、schema 版本、必需扩展、写权限探测及上游可达（超时返回 503 且不泄露 DSN）。dev/test 允许固定开发 key、mock、明确打印“dev only”。
- Compose：gateway 通过 `GATEWAY_DATABASE_URL` 连接自定义 PostgreSQL 17 服务（`pgdata` 卷持久化），初始化时创建 `cairn_gateway` 库并执行 golang-migrate；healthcheck；agent/toolservice 仅内部网络暴露，不暴露数据库端口。
- 数据演练：PostgreSQL migration 空库/重复/失败阻断与 dirty 恢复、重启恢复（streaming→cancelled）、pending 审批跨重启保留、`pg_dump`/`pg_restore` 备份恢复后会话/消息/事件/审批可查、幂等重放、合成数据 seed/reset（非 prod 拒绝）、prod 闸门拒绝 dev 配置。
- 文档落点：扩展 `database.md`（session/message/event/approval/handoff/audit/idempotency 表结构、类型/约束/索引、顺序分配与事务、可观测指标、备份恢复与回退）、`operations.md`（trace/审计/指标查询、故障目录）、`environment.md`、`security.md`（PII、principal、审批安全）、`testing.md`（评测命令与场景）、`architecture.md`（审批暂停恢复、会话回合时序）、新 runbook `graceful-shutdown-and-crash-recovery.md`、`task-recovery-idempotent-replay.md`（基础版，I8 扩展）、`postgres-backup-restore.md`（与 I5 共用并扩展 gateway 库），更新 contracts/fixtures、roadmap、README；产出 `docs/test-reports/YYYY-MM-DD-add-core-loop-closure.md`。

## Risks / Trade-offs

- [网关编排变重] → 保持 handler 极薄、service 只编排、规则在 domain；Python 保持无状态纯计算，避免循环依赖。
- [PostgreSQL 并发写与长流锁] → 不把长流放在 DB 事务里；回合互斥通过进程内 per-session mutex + `sessions` 行 `FOR UPDATE`/部分唯一索引兜底；事件按短事务批量持久化并受 deadline/`statement_timeout` 约束；唯一冲突 `23505` 映射 `409 CONFLICT`，死锁/序列化失败 `40P01`/`40001` 回滚后有界重试；单实例部署为最小版，多实例共享 PostgreSQL 时仍依赖锁/CAS 与唯一约束（后置扩展验收）。
- [心跳与上游事件并发乱序] → 所有 SSE 写入经单一事件循环/带锁 writer，序号在写入点分配；测试模拟慢流与边界时间。
- [审批恢复状态机复杂] → 状态仅 `pending/approved/rejected/expired/completed/failed`，CAS 迁移；测试覆盖并发双决策、过期、篡改参数、重启。
- [上下文估算非精确] → 文档注明估算器与替换接口，保留安全余量（预算的 80% 或减固定余量）；超限宁可 `BUDGET_EXCEEDED` 不超发。
- [脱敏规则误伤/遗漏] → 规则集中、白名单测试普通文本、对抗标记测试；文档声明非完备 DLP，日志不记全文。
- [指标仅进程内] → 满足最小可观测与架构讲解，重启归零；集中监控后置扩展并写入文档。
- [评测用例与真实模型偏差] → mock 确定性用于回归门禁；真实模型 smoke 可选 `RUN_REAL_LLM=1` 不计入门禁。

## Migration Plan

1. 保持 I4/I5 回归全绿后新增 golang-migrate migration `go/migrations/gateway/0001_create_state_tables.sql`（独立 `cairn_gateway` 库/迁移角色）；启动前校验 schema 版本与必需扩展，高风险迁移前按 runbook 做 `pg_dump`/已校验备份点，失败则停服/`/ready` 503 并按 runbook 恢复。
2. 先实现 gateway repository/domain 与 session API（无流），再接入流式回合持久化与 seq，再接审批与续跑，最后指标/评测/脱敏。
3. 旧 `POST /v1/chat` 无状态路径继续工作（不写入会话或使用匿名临时会话，按实现选择：保持完全不持久化以兼容 I4）。
4. 回滚：新表增量、旧接口兼容；遵循 expand-contract，镜像回退到 I5 tag 时忽略新增表，不破坏旧数据；破坏性清理留到后续版本；必要时用备份点/前滚修复，不盲目执行 down migration。旧表无破坏性变更。

## Test Plan（正面 / 反面 / 对抗 / 补充）

**替身**：Python fake `LLMClient`（脚本化：慢流/畸形 JSON/多工具/审批/超时/取消/负用量）、fake `ToolExecutor`、fake clock/token estimator；Go `httptest` fake Python SSE server（慢流、截断、乱序、重复、心跳缺失、超大事件）、testcontainers-go 自定义 PostgreSQL 17 临时测试库（或 `TEST_DATABASE_URL`；缺环境显式失败）、可控 clock、fake AgentClient；compose+mock 用于 e2e；评测只用 mock。

| 类型 | 场景示例 | 层级与落点 |
|---|---|---|
| 正面 | 会话创建/消息持久化/查询；多轮流式顺序 seq；批准续跑、拒绝继续；请求转人工→暂停→操作员回复恢复/取消；查询人工上下文后续对话；合法认证透传；上下文裁剪；用量统计；heartbeat；`make eval` 通过；指标计数 | domain 单测、Go httptest 集成、Python service 单测、契约测试、mock e2e |
| 反面 | 同会话并发 409；暂停期间发消息 409；断开取消落库；上游截断/超时；审批过期/重复决策；畸形输出；超预算；非法 token/401/403/404；PostgreSQL 不可用/约束冲突/迁移版本不兼容时 `/ready` 或启动失败；跨会话归属拒绝 | 单元/httptest/testcontainers 集成/e2e |
| 对抗 | 伪造 principal/内部头、直连 Python、篡改审批参数、并发双决策/幂等冲突、伪装操作员回复/越权取消 handoff、提示词注入、日志/审计脱敏扫描、指标泄露、超大/畸形 SSE、心跳/序号边界、重启不自动执行审批 | 安全测试、race、契约扫描、e2e 故障注入 |
| 补充 | `go test -race ./...`；重启恢复 streaming→cancelled；PostgreSQL 17 `pg_dump`/`pg_restore` 备份恢复演练；migration 空库/上一版本升级/重复执行/失败 dirty 阻断；约束/索引（EXPLAIN）验证；seed/reset prod 拒绝；req_id 全链路串联；评测确定性；架构 import 检查；docs-check | integration、drill 脚本、架构测试、测试报告 |

**入口/退出**：入口=编译/lint/PostgreSQL 17 迁移就绪/mock 可运行；退出=`make check`（含 eval、race、e2e、docs-check）全绿、Requirement/Scenario 追踪 100%、无 blocker/critical、报告与 runbook 完成。

**不测项**：真实模型质量/稳定性（可选 smoke）；多实例共享状态/分布式锁；外部监控栈；K8s；多租户完整隔离；真实 PII（仅合成标记）。

## Documentation Updates（I6）

- 扩展：`docs/architecture.md`（会话回合/审批恢复时序）、`docs/contracts.md` + `contracts/*.json`（sessions/approvals/SSE 新事件/`/metrics`）、`docs/database.md`（gateway 库表/索引/约束/迁移/观测/备份恢复/回退）、`docs/environment.md`、`docs/operations.md`、`docs/security.md`、`docs/testing.md`、`docs/development.md`（`make eval`）、`docs/architecture.md`（状态更新/扩展边界）、`docs/roadmap.md`、`README.md`。
- 新增：`docs/runbooks/graceful-shutdown-and-crash-recovery.md`、`docs/runbooks/task-recovery-idempotent-replay.md`（基础版，I8 扩展）、`prompts/system.md` 或配置示例、`docs/test-reports/YYYY-MM-DD-add-core-loop-closure.md`；扩展 `docs/runbooks/postgres-backup-restore.md` 覆盖 gateway 库。
- `make docs-check` 扩展检查新章节/追踪矩阵/脱敏；runbook 演练日期回填。

## Open Questions

- `RESPONSE_SCHEMA_PATH` 默认未配置时仅做文本输出与工具参数校验（最小版）；需要强结构化输出时配置 schema，行为已在 spec 覆盖，不阻塞实现。
- `POST /v1/sessions/{id}/messages?stream=false` 是否作为长期兼容接口保留由 contracts 决定；实现先提供以简化非流式客户端/测试。
