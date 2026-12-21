# Proposal: add-core-loop-closure

## Why

I5 之后 Agent 能并发调工具并拿到受控结果，但一次“可交付的对话”还缺闭环：消息没有持久化与顺序/幂等语义，进程重启或客户端断开后状态丢失；上下文会无限增长；模型可能输出畸形内容或无界消耗预算；敏感/有副作用的工具调用无法暂停等待人工批准；流缺少心跳/空闲超时，代理或网络抖动时看似卡死；没有可追踪的步骤审计与最小评测，无法证明核心链路正确。这些属于全局核心链路（`docs/architecture.md`）中不能裁剪的能力，必须在 I6 以最小版本补齐。

## What Changes

- **会话状态**：Go 网关拥有独立 PostgreSQL 17 状态库 `cairn_gateway`（session/message/message_event/approval/handoff/audit/idempotency；GORM v2 统一业务 SQL/事务（常规 CRUD 用模型，锁/复杂 SQL 用同事务参数化 Raw/Exec/Clauses），golang-migrate 版本化迁移），Python 不直连数据库，服务间禁止跨库 SQL；每会话回合锁、单调 `seq`、消息状态机 `streaming/done/cancelled/error`、请求幂等键与取消落库。
- **上下文与护栏**：Python 侧上下文裁剪/摘要规则（保留最近轮次、token 估算、预算内摘要），最大轮次/工具调用沿用 I5 并统一预算；Token/费用统计写入完成事件；Prompt 外部可配置、结构化输出与工具参数校验、畸形输出处理；用户输入与系统提示分离。
- **人在回路**：工具调用前的策略判定与审批暂停/恢复；审批记录持久化、过期、一次性使用、决策接口；批准后继续执行并保持顺序，拒绝时回填拒绝结果继续对话；转人工基础（请求暂停会话、操作员回复恢复、所属用户取消、权限与审计）。
- **流式可靠性**：SSE heartbeat、空闲超时、事件 `seq`/结束 flush、上游截断检测、断开取消与落库；流开始后不重试；代理禁用缓冲头。
- **可观测与评测**：每回合步骤 trace（持久化 + 日志）、最小请求/耗时/错误指标 `/metrics`、principal 透传与内部鉴权、PII/密钥脱敏、固定评测用例与 `make eval`。
- **工程基线**：新增 gateway PostgreSQL 17 migration（`0001_create_state_tables.sql`，独立 `cairn_gateway` 库/迁移目录/角色）、Viper/pydantic-settings 配置项、环境文档、runbook（崩溃恢复、幂等重放、PostgreSQL 备份恢复）、真实 PostgreSQL 17 约束测试与报告；compose 复用自定义 PostgreSQL 17 镜像与卷，不再为 gateway 单独挂数据卷。
- 明确 `POST /v1/sessions` / 会话消息接口、审批接口、`/metrics` 契约与 SSE 事件字段演进；保持 I4/I5 契约兼容。

## Capabilities

### New Capabilities

- `conversation-state`：会话、消息生命周期、顺序、幂等、持久化与恢复。
- `agent-guardrails`：上下文预算/裁剪、token/费用、Prompt/输出契约、预算护栏。
- `human-in-the-loop`：审批策略、暂停/恢复、安全校验与审计。
- `streaming-reliability`：heartbeat、空闲超时、顺序与 flush、断开取消、截断检测。
- `observability-evaluation`：步骤 trace、指标、principal/PII、评测用例与命令。

### Modified Capabilities

- 无（I5 的 `tool-execution`/`tool-service`/`runtime-foundations` 行为保持；审批暂停作为循环外层编排扩展）。

## Impact

- 代码：Go `cmd/gateway`、`internal/apps/gateway/{app,config,router}` 与 `internal/modules/conversation/{handler,service,domain,repository}`、平台包（`platform/database`、Viper 配置、统一响应/中间件）扩展；Python `api/`、`services/`、`domain/`、`domain/agent/`、`infrastructure/`、`eval/`；新增 `go/migrations/gateway/0001_create_state_tables.sql`；`mock` 替身保持 I4 契约兼容。
- 契约：新增 sessions/messages/approvals 接口与 SSE `heartbeat`、`progress`（预留）、`approval_required` 字段；`docs/contracts.md` 与 fixtures 同步。
- 依赖：复用 I5 的 PostgreSQL 17 自定义镜像、GORM v2/golang-migrate/Viper（pgx 仅平台驱动/连接池细节） 与 testcontainers-go 测试基线；无新增重依赖。数据仅合成。
- 非破坏性：`/v1/chat` 无状态用法保持；新接口增量提供。超出：多级审批、策略引擎、LLM 摘要服务化、分布式 session、OTel/Langfuse、LLM-as-judge 评测为后置扩展。
