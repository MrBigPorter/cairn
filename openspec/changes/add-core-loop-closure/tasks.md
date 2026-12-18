# Tasks

> 本 change 尚未实施；任务完成并验证后勾选。前置：`add-tool-core` 已实施并通过验收。

## 1. 基线与契约/配置

- [ ] 1.1 确认 I5 `make check` 回归全绿并记录基线；更新 `docs/contracts.md` 与 `contracts/sse-events.json`（`heartbeat`/`approval_required`/`done.usage`）及新接口契约 fixtures，补契约测试
- [ ] 1.2 扩展 `.env.example` 与配置校验（I6 变量、prod 必填密钥/禁 mock/metrics 开关），单测覆盖 dev 默认与 prod 闸门拒绝
- [ ] 1.3 扩展 Go/Python 日志、redaction、metrics 平台能力与共享测试向量（密钥/PII 标记/正常文本）；实现 `X-Internal-Token`、principal 头覆盖/校验、`401/403/404` 归属规则；安全单测覆盖伪造头、直连内部服务、越权会话

## 2. 会话状态与持久化（Go gateway）

- [ ] 2.1 新增 `go/migrations/gateway/0001_create_state_tables.sql`（sessions/messages/message_events/approvals/handoffs/idempotency_keys/audit_events） 与 migration 测试（空库/重复执行/失败不破坏数据）；更新 `docs/database.md`
- [ ] 2.2 实现 gateway domain（Session/Message/MessageStatus/Approval 状态机与规则、端口）与单测（合法/非法状态迁移、过期/一次性/归属规则）
- [ ] 2.3 实现 repository（session/message/event/idempotency/audit/approval、WithTx、row↔domain、驱动错误翻译）与临时 SQLite 集成测试（正/反/约束冲突/事务回滚）
- [ ] 2.4 实现 `SessionService` + handler：`POST /v1/sessions`、`GET /v1/sessions/{id}`、`GET /v1/sessions/{id}/messages`、归属校验与分页/`after_seq`；httptest 覆盖 200/201/401/403/404
- [ ] 2.5 实现会话回合锁（per-session mutex + DB 活跃校验）与 `409 CONFLICT`；并发测试/race 覆盖同会话竞争与跨会话并行

## 3. 流式回合、生命周期与幂等

- [ ] 3.1 实现 `ChatService.StartTurn`：幂等检查/重放/冲突、用户消息与助手占位持久化、加载历史/summary、调用 Python 流式客户端
- [ ] 3.2 实现单 writer SSE 事件循环：会话 `seq` 分配与持久化、事件转发、独立心跳定时器、终态唯一与 flush、响应头；Go httptest 覆盖顺序/边界/并发不串流
- [ ] 3.3 实现上游客户端截断/畸形/乱序/错误检测与会话内错误事件、流前 HTTP 502/504；接 Python `Done.usage`/summary 更新消息与会话累计
- [ ] 3.4 实现取消传播（客户端断开、deadline、SIGTERM）、`cancelled` 落库、会话锁释放与资源清理；集成测试断言上游 context 取消与无 goroutine 泄漏
- [ ] 3.5 实现 `POST /v1/sessions/{id}/messages`（SSE 与 `?stream=false`）及幂等重放返回持久化事件/结果；契约与 e2e 测试通过
- [ ] 3.6 实现启动恢复（残留 `streaming`→`cancelled`，pending 审批保留）与优雅退出流程；重启集成测试验证

## 4. 审批（人在回路）

- [ ] 4.1 Python 实现工具审批策略（`TOOL_APPROVAL_REQUIRED`）与 `PendingApproval` 输出；单测覆盖命中/未命中/不执行工具
- [ ] 4.2 Go 实现审批创建、token 生成/hash、`approval_required` 事件、`awaiting_approval` 终态与持久化；集成测试验证工具未执行、重启保留
- [ ] 4.3 实现 `GET /v1/sessions/{id}/approvals`、`POST .../approvals/{id}` 决策 CAS、token/归属/过期校验、决策幂等与 `409`；并发双决策 race 测试
- [ ] 4.4 实现批准/拒绝续跑：向 Python 传持久化 tool_call + 决策（忽略客户端参数）、续流 `seq` 连续、工具幂等键复用、拒绝回填继续；e2e 覆盖批准/拒绝/下游失败
- [ ] 4.5 实现过期惰性判定与后台清理器（可配置间隔、可注入 clock）；单测/集成测试覆盖过期批准、清理不误删有效审批
- [ ] 4.6 审批与执行审计事件落库/日志关联测试（含脱敏）
- [ ] 4.7 实现转人工基础：`handoffs` 表（含于 `0001_create_state_tables.sql`）、domain 状态机与 CAS、`request_handoff` 工具/内部事件、`POST/GET /v1/sessions/{id}/handoff(s)`、操作员回复（`HANDOFF_OPERATOR_PRINCIPALS`、追加 `operator` 消息、恢复会话）、所属用户取消、暂停期间 409、并发回复/取消冲突、审计/脱敏与重启保留；httptest/e2e 覆盖正/反/越权/并发

## 5. Python 上下文、输出契约与护栏

- [ ] 5.1 实现 `context_budget`（token 估算、裁剪/提取式摘要、无法容纳报错、系统提示独立）与单测（长历史/超限/注入文本/摘要降级）
- [ ] 5.2 实现 `prompt_contract`（外部 system prompt/schema 加载、输出与工具参数校验、畸形输出有限修复、不可信数据标记、内部提示泄露检查）与单测（正/反/注入/空/超长）
- [ ] 5.3 实现 `guardrails`（token/费用估算与累计、负值/缺失元数据安全处理、每回合预算上限 `BUDGET_EXCEEDED`、终止原因统一）与单测
- [ ] 5.4 更新 mock LLM 支持脚本化故障（慢流/畸形/审批/多工具/取消/用量异常），仅 dev/test 可启用；配置 prod 禁用校验测试
- [ ] 5.5 集成 `ChatService` 无状态内部接口（history/summary/approval_decisions 可选字段，兼容 I4 `{"message"}`），更新/新增 Python 单元与契约测试

## 6. 流式可靠性与观测/评测

- [ ] 6.1 实现/校准网关空闲超时、heartbeat 间隔、截断检测与终态后停止转发；慢流/边界/乱序/超大事件 httptest 覆盖
- [ ] 6.2 实现网关 `/metrics` 低基数指标与并发安全；测试计数、失败/取消/工具/审批计数与无敏感标签
- [ ] 6.3 实现 PII/密钥脱敏与模型输出最小检查接入日志/审计/错误/SSE 转发；自动化扫描测试（日志/指标/响应原文不出现标记）
- [ ] 6.4 实现 trace 步骤记录与 req_id 全链路串联（Go/Python/toolservice 日志、持久化事件/审计）；测试按 req_id 聚合且并发不串号
- [ ] 6.5 编写 `python/src/cairn/eval/cases/core_loop_cases.json`（覆盖普通回答、工具、多工具并发、部分失败、预算/畸形输出、审批批准/拒绝、取消、脱敏等合成用例）与 runner，接入 `make eval`/`make check`；测试确定性/失败检出/无真实数据密钥

## 7. 演练、文档与报告

- [ ] 7.1 更新 `docs/architecture.md`（含能力状态与拓扑/时序）、`environment.md`、`database.md`、`operations.md`、`security.md`、`testing.md`、`development.md`、`roadmap.md`、`README.md`；`make docs-check` 扩项通过
- [ ] 7.2 新增 runbook `graceful-shutdown-and-crash-recovery.md`、`task-recovery-idempotent-replay.md`（症状/诊断/恢复/验证/回滚/上次演练日期）并执行重启恢复、待审批保留、幂等重放、SQLite 备份恢复、migration 重复执行、seed/reset prod 拒绝、prod 闸门演练，记录证据与演练日期
- [ ] 7.3 Compose 增加 gateway SQLite 卷/healthcheck/内部网络隔离与 `.env.example`；验证非 root、healthcheck、依赖顺序、重启保留数据
- [ ] 7.4 产出 `docs/test-reports/YYYY-MM-DD-add-core-loop-closure.md`（11 章、Requirement 追踪矩阵、四类场景/演练结果、缺陷与结论，无 blocker/critical）并链接到 README/testing/报告索引/本 change
- [ ] 7.5 运行 `make check`（lint、架构检查、test、`go test -race ./...`、e2e、eval、docs-check）与 `openspec validate add-core-loop-closure --strict` 全部通过；评审后归档

## Workflow follow-up

- 验证通过后 `openspec archive add-core-loop-closure`；按 README 每阶段固定流程 commit/tag（需用户明确同意后执行）。
