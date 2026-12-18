## Purpose

为耗时较长的 Agent 工作提供可持久化、可观察、可恢复的异步任务能力：任务与事件存入 Go 网关独占的 PostgreSQL 17 数据库 `cairn_gateway`（任务表含 state、lease_until、attempt、heartbeat_at、next_run_at、dedupe_key、error_code、payload；`FOR UPDATE SKIP LOCKED` 租约领取），客户端可幂等提交并订阅进度/结果，worker 以租约与重试可靠执行，取消可传播，进程重启或崩溃后可恢复且不重复副作用，使长任务不再依赖单一长连接。

## ADDED Requirements

### Requirement: 任务持久化与状态机
系统 SHALL 在 Go gateway 独占的 PostgreSQL 17 数据库 `cairn_gateway` 持久化任务记录（类型、归属 principal/tenant、payload、state、attempt、max_retries、next_run_at、lease_until、heartbeat_at、worker_id、dedupe_key、progress、result、error_code、时间戳）与有序任务事件（golang-migrate 版本化迁移；GORM v2 常规 CRUD + pgx v5 锁/CAS/批量 SQL）；对外任务状态限于 `pending`、`running`、`succeeded`、`failed`、`cancelled`（`queued`/`retry` 映射为 `pending`），状态迁移 MUST 遵循合法路径（终态不可再变）；输入与结果 SHALL 有大小上限且不存密钥/明文敏感字段。系统 SHALL 提供提交、查询与列表接口，仅任务所属 principal 可访问（越权返回 `403`/`404`）。

#### Scenario: 提交并成功完成（正面）
- **WHEN** 客户端提交合法的 `agent_chat` 任务且执行成功
- **THEN** 任务从 `pending`→`running`→`succeeded`，查询返回结果与时间戳，事件按序持久化，列表只显示本人任务

#### Scenario: 非法状态迁移（反面）
- **WHEN** 内部逻辑试图把 `succeeded` 改为 `running` 或写入未知状态
- **THEN** 领域层拒绝并返回冲突/校验错误，数据库不变

#### Scenario: 越权访问/操作任务（对抗）
- **WHEN** principal A 查询、订阅、取消 principal B 的任务
- **THEN** 返回 `403 FORBIDDEN` 或 `404 NOT_FOUND`，不泄露任务是否存在、进度或结果

#### Scenario: 非法任务类型/超大输入（反面）
- **WHEN** 提交未知类型、缺必填参数或超大输入
- **THEN** 返回 `400 INVALID_REQUEST`/`413 PAYLOAD_TOO_LARGE`，不创建任务

### Requirement: 幂等提交与不重复副作用
系统 SHALL 支持提交幂等键（`Idempotency-Key` 头或 body）：同 principal、同键、同请求体返回同一任务（标记重放）且只执行一次；同键不同请求体 MUST 返回 `409 CONFLICT`。任务执行产生的外部效果 SHALL 使用由任务 ID 派生的稳定幂等键或本身幂等操作；后台任务上下文 MUST 禁止需要人工审批的工具调用（返回结构化拒绝结果），并限制工具集合为受信任/幂等工具，避免恢复重试造成重复副作用。

#### Scenario: 幂等提交重放（正面）
- **WHEN** 客户端用同一幂等键重复提交相同任务请求
- **THEN** 返回同一 `task_id`，任务只创建一次、只执行一次，响应为幂等重放

#### Scenario: 幂等键复用不同请求（对抗）
- **WHEN** 客户端用同一幂等键提交不同输入或类型
- **THEN** 返回 `409 CONFLICT`，不修改原任务也不创建新任务

#### Scenario: 恢复重试不重复副作用（补充）
- **WHEN** 任务在产生持久结果后崩溃并由恢复流程重新执行
- **THEN** 下游/会话通过稳定幂等键识别已处理，最终结果仅落库一次，无重复副作用

#### Scenario: 后台任务触发审批工具（对抗）
- **WHEN** 任务执行中模型尝试调用需要人工审批的工具
- **THEN** 系统不暂停等待也不执行，返回结构化拒绝/失败结果，任务按策略结束并记录

### Requirement: Worker 领取、租约、重试与恢复
系统 SHALL 由可配置并发度的 worker 通过 PostgreSQL `FOR UPDATE SKIP LOCKED` 租约领取可执行任务（写 `lease_until`、`heartbeat_at`、`worker_id` 并递增 `attempt`），续租与终态写入使用租约 CAS，避免同一任务被并发执行或失租 worker 覆盖结果；瞬时错误（上游超时/不可用、限流、服务不可用）SHALL 在最大重试次数内按有界指数退避重试，非瞬时错误（校验、禁止、取消、内部逻辑）MUST NOT 重试；达最大执行次数后进入 `failed`（死信，保留 error_code），授权运维可人工重试并写审计；服务启动/重启时 SHALL 将租约已过期的 `running` 任务恢复为可重试（或达上限则 `failed`）并保留尝试记录；取消请求 SHALL 在状态机允许时（pending→cancelled，running 标记取消并传播 context）生效，终态任务取消幂等返回当前状态。

#### Scenario: 瞬时失败后重试成功（正面）
- **WHEN** 任务首次尝试遇到上游超时，第二次成功
- **THEN** 记录两次尝试与退避，最终 `succeeded`，事件/日志含 attempt 变化

#### Scenario: 达到重试上限失败（反面）
- **WHEN** 任务持续遇到可重试错误并超过最大重试次数
- **THEN** 任务变为 `failed`，保存最后错误码与安全 message，不再被领取

#### Scenario: 进程崩溃后租约过期恢复（补充/对抗）
- **WHEN** worker 在执行任务时崩溃/被杀，`lease_until` 过期后服务重启
- **THEN** 该任务被重新领取并最多按重试上限完成或失败，不会被永久卡在 `running`，也未被两个 worker 同时执行；失去租约的迟到结果被 CAS 拒绝

#### Scenario: 取消运行中/待执行任务（正面）
- **WHEN** 所属客户端取消 `pending` 或 `running` 任务
- **THEN** `pending` 立即 `cancelled`；`running` 传播取消到下游后以 `cancelled` 结束，不产出成功结果；再次取消幂等

### Requirement: 进度事件、SSE 订阅与重放
任务执行 SHOULD 持续上报进度事件 `progress`（任务内单调 `seq`、状态、步骤、可选百分比/安全消息），事件持久化在 PostgreSQL `task_events` 并在任务行锁下递增序号；系统 SHALL 提供任务事件 SSE 订阅：先重放已持久化事件（支持 `after_seq` 或 `Last-Event-ID`），再实时推送新事件，发送 `heartbeat`（不占业务 seq）并在任务终态发送唯一 `done`/`error` 终态后关闭；订阅 MUST NOT 因客户端断开影响任务继续执行，重连可按已收 `seq` 续订不丢失/不重复业务事件。

#### Scenario: 实时订阅与终态（正面）
- **WHEN** 客户端订阅一个运行中任务的事件流
- **THEN** 按 `seq` 递增收到进度事件、心跳，最后收到唯一终态事件并关闭流

#### Scenario: 重连重放（补充）
- **WHEN** 客户端断开后以最后收到的 `seq` 重新订阅
- **THEN** 从下一条事件继续，不重复已收事件也不遗漏，已完成任务可重放历史后立即关闭

#### Scenario: 非法/越界 seq 与并发订阅（对抗）
- **WHEN** `after_seq` 为负数/非数字/超大值，或大量客户端并发订阅同一/不同任务
- **THEN** 非法参数返回 `400`，并发订阅互不串流、无数据竞争（race 测试通过）、慢客户端不阻塞任务执行

#### Scenario: 客户端断开不影响任务（反面）
- **WHEN** 订阅客户端在任务运行中断开连接
- **THEN** 任务继续执行并持久化进度/结果，稍后查询或重新订阅可获取完整状态
