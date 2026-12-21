# Tasks

> 本 change 尚未实施；任务完成并验证后勾选。前置：`add-tool-core` 已实施并通过验收。

## 1. 基线与契约/配置

- [ ] 1.1 确认 I5 `make check` 回归全绿并记录基线；更新 `docs/contracts.md` 与 `contracts/sse-events.json`（`heartbeat`/`approval_required`/`done.usage`）及新接口契约 fixtures，补契约测试
- [ ] 1.2 扩展 `.env.example` 与配置校验（I6 变量、prod 必填密钥/禁 mock/metrics 开关），单测覆盖 dev 默认与 prod 闸门拒绝
- [ ] 1.3 扩展 Go/Python 日志、redaction、metrics 平台能力与共享测试向量（密钥/PII 标记/正常文本）；实现 `X-Internal-Token`、principal 头覆盖/校验、`401/403/404` 归属规则；安全单测覆盖伪造头、直连内部服务、越权会话

## 2. 会话状态与持久化（Go gateway）

- [ ] 2.1 新增 `go/migrations/gateway/0001_create_state_tables.sql`（独立 `cairn_gateway` 数据库与迁移/运行时角色分离；UUIDv7/TIMESTAMPTZ/JSONB/CHECK/唯一与部分唯一约束/索引；sessions/messages/message_events/approvals/handoffs/idempotency_keys/audit_events）与 golang-migrate 嵌入及 migration 测试（空库/上一版本升级/重复执行/失败 dirty 阻断/索引与约束验证）；启动校验 schema 版本与必需扩展；更新 `docs/database.md`
- [ ] 2.2 实现 gateway domain（Session/Message/MessageStatus/Approval 状态机与规则、端口）与单测（合法/非法状态迁移、过期/一次性/归属规则）
- [ ] 2.3 实现 repository（session/message/event/idempotency/audit/approval；GORM v2 模型 + 同事务参数化 Raw/Exec/Clauses（`FOR UPDATE`/CAS/序号分配）；WithinTransaction/FromContext、row↔domain、PostgreSQL SQLSTATE 翻译：`23505`→CONFLICT、`40001`/`40P01` 回滚后有界重试）与 testcontainers-go 自定义 PostgreSQL 17 集成测试（正/反/约束冲突/事务回滚/并发序号唯一/查询计划）
- [ ] 2.4 实现 `SessionService` + handler：`POST /v1/sessions`、`GET /v1/sessions/{id}`、`GET /v1/sessions/{id}/messages`、归属校验与分页/`after_seq`；httptest 覆盖 200/201/401/403/404
- [ ] 2.5 实现会话回合锁（per-session mutex + `sessions` 行锁/活跃消息部分唯一索引兜底）与 `409 CONFLICT`；真实 PostgreSQL 并发测试/race 覆盖同会话竞争、跨会话并行、重启后流式消息恢复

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
- [ ] 7.2 新增 runbook `graceful-shutdown-and-crash-recovery.md`、`task-recovery-idempotent-replay.md`（症状/诊断/恢复/验证/回滚/上次演练日期）并扩展 `postgres-backup-restore.md`；执行重启恢复、待审批保留、幂等重放、PostgreSQL `pg_dump`/`pg_restore` 备份恢复、migration 空库/上一版本/重复执行/失败阻断、数据一致性核对、seed/reset prod 拒绝、prod 闸门演练，记录证据与演练日期
- [ ] 7.3 Compose 增加 gateway 对 PostgreSQL 17 的依赖/healthcheck/内部网络隔离与根 `.env.example`/`python/.env.example` 对齐（移除本地状态文件卷）；验证非 root、healthcheck、依赖顺序、重启保留数据、数据库初始化/迁移顺序
- [ ] 7.4 产出 `docs/test-reports/YYYY-MM-DD-add-core-loop-closure.md`（11 章、Requirement 追踪矩阵、四类场景/演练结果、缺陷与结论，无 blocker/critical）并链接到 README/testing/报告索引/本 change
- [ ] 7.5 运行 `make check`（lint、架构检查、test、`go test -race ./...`、e2e、eval、docs-check）与 `openspec validate add-core-loop-closure --strict` 全部通过；评审后归档

## 8. 集成验收与对抗性反查

### 测试矩阵

> 每行对应 `specs/*/spec.md` 的 `#### Scenario:` 或具体测试；第三列写测试名、命令或 tasks 编号。
> 不适用必须写具体原因，不能写「无 / N/A / 待补」。

| 维度 | 状态 | 验证方式 / 不适用原因 |
|---|---|---|
| 正例 | 覆盖 | 会话创建/消息流式/审批批准与拒绝/转人工/评测用例；tasks 2.4、3.5、4.4、4.7、5.5、6.5 |
| 反例 | 覆盖 | 非法状态迁移、401/403/404/409、畸形输出、非法审批决策、过期审批；tasks 2.2、2.4、3.3、4.3、5.2 |
| 并发 | 覆盖 | 同会话回合锁竞争、并发双审批决策 CAS、并发订阅/流不串 seq、race；tasks 2.5、3.2、4.3、6.1 |
| 异常故障 | 覆盖 | 上游超时/断流/乱序、PostgreSQL 连接失败/约束冲突/死锁重试/迁移失败、下游失败续跑回填、取消传播；tasks 2.1、2.3、3.3、3.4、4.4、6.1 |
| 生命周期 | 覆盖 | 启动恢复残留 streaming、重启保留审批、SIGTERM 取消、清理器与 goroutine 无泄漏；tasks 3.4、3.6、4.5、7.2 |
| 数据量 | 覆盖 | 历史加载/上下文预算裁剪与摘要、消息分页 `after_seq`、事件大流与心跳；tasks 2.4、5.1、6.1 |
| 安全 | 覆盖 | 越权会话/审批、伪造 principal/内部令牌、审批 token 篡改、prompt 注入与 PII/密钥脱敏扫描；tasks 1.3、4.3、5.2、6.3 |

### 动手前三问

- 并发 100 个会怎样：同会话竞争 409、审批 CAS 只成功一次、SSE 单 writer 顺序，由 tasks 2.5、3.2、4.3 覆盖。
- 数据 10 万条会怎样：长历史裁剪/摘要、消息分页与响应大小限制，由 tasks 2.4、5.1、6.1 覆盖。
- 进程被 kill 会怎样：残留 `streaming`→`cancelled`、pending 审批保留、幂等重放与 PostgreSQL 恢复，由 tasks 3.6、7.2 覆盖。

### 跨层时序三问

- 谁必须先于谁：会话锁→幂等检查→用户/助手消息持久化→上游流；审批决策 CAS 先于续跑；见 tasks 3.1、3.2、4.3、4.4。
- 一个成功一个失败怎样：事件持久化失败不得写终态；流中断落 cancelled/error 且不重复调用工具；见 tasks 3.2、3.3、3.4、4.4。
- 中间被 kill 留下什么状态：活动会话残留 streaming 由启动恢复处理，审批不丢，幂等键可重放；见 tasks 3.6、7.2。

## Workflow follow-up

- 验证通过后 `openspec archive add-core-loop-closure`；按 README 每阶段固定流程 commit/tag（需用户明确同意后执行）。
