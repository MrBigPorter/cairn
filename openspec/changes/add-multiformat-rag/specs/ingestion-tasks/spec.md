## ADDED Requirements

### Requirement: PostgreSQL 任务表与租约状态机
系统 SHALL 在 Go ragservice 独占的 `cairn_ragservice` PostgreSQL 17 数据库维护任务表与事件表（golang-migrate；GORM v2 模型 + 同事务参数化 Raw/Exec/Clauses（锁/复杂 SQL），pgx 仅平台驱动实现细节；禁止跨服务 SQL 与 AutoMigrate）。任务字段至少含 `state`、`lease_until`、`attempt`、`heartbeat_at`、`next_run_at`、`dedupe_key`、`error_code`、`payload`、`progress`、`result`、租户与时间戳；状态限于 `queued`/`running`/`retry`/`succeeded`/`failed`/`cancelled`，终态不可再变。

系统 MUST 建立队列、租约、活动去重唯一与租户列表索引，并通过 `FOR UPDATE SKIP LOCKED` 领取、心跳续租 CAS 与终态 CAS 防止双跑和失租覆盖；不引入 Redis/Celery。

#### Scenario: 任务创建与并发领取（正面）
- **WHEN** 上传触发任务，多个 Go worker/调度协程并发领取
- **THEN** 同一任务仅被一个执行者领取并递增 `attempt`，写入 `worker_id`/`lease_until`/`heartbeat_at`，其余执行者领取其它任务或空，`FOR UPDATE SKIP LOCKED` 无长时间阻塞

#### Scenario: 重复任务与非法状态（反面）
- **WHEN** 相同 `dedupe_key` 活动任务重复提交，或尝试非法状态迁移/终态修改
- **THEN** 返回既有任务或 `409 CONFLICT`，非法状态迁移被拒绝且数据不变

#### Scenario: 并发提交相同幂等键（并发）
- **WHEN** 同一租户并发上传相同内容并同时提交任务
- **THEN** 唯一 partial index 保证仅一个活动任务，竞争失败方收敛到同一 `job_id`，无重复解析/重复文档版本

#### Scenario: 失租执行者迟到提交（对抗）
- **WHEN** 执行者心跳/续租失败或任务已被恢复并重新领取，原执行者迟到提交完成/失败结果
- **THEN** 基于 `worker_id` + `state='running'` 的 CAS 拒绝迟到写入并记录安全日志/指标，任务正确归属新租约

### Requirement: 重试、退避、死信与人工重试
系统 SHALL 对瞬时错误（上游/模型/存储/子进程临时失败、超时、限流、PostgreSQL 可重试 SQLSTATE）在 `max_retries` 内按有界指数退避设置 `state='retry'` 与 `next_run_at`；对不可重试错误（类型/大小/损坏/权限/取消）直接进入终态 `failed`；达到最大尝试次数仍失败的任务 SHALL 进入死信 `failed` 并保留 `error_code`；授权管理员 SHALL 可人工重试死信（新尝试、记录审计、幂等键/单文档锁避免重复版本），终态任务取消幂等返回当前状态。任务成功/失败 SHALL 清理或标记临时产物，留存必要结果摘要与错误码，不泄露内部堆栈/密钥/原文。

#### Scenario: 瞬时错误退避后成功（正面）
- **WHEN** 任务首次执行遇到可重试上游超时，后续依赖恢复
- **THEN** 任务进入 `retry` 并按退避时间后重新领取，最终 `succeeded`，attempt 与事件记录完整，不产生重复文档版本

#### Scenario: 达到上限进入死信并人工重试（异常故障）
- **WHEN** 可重试错误持续超过 `max_retries`，之后授权管理员触发人工重试且依赖已恢复
- **THEN** 原任务进入 `failed` 死信并保留 `error_code`，人工重试创建/重置新尝试并写审计，成功后只生成一个有效版本且权限不足的人工重试返回 `403`

#### Scenario: 不可重试错误不重试（反面）
- **WHEN** 任务遇到解析损坏、不支持的内部类型、超限或权限错误
- **THEN** 立即 `failed` 且 `attempt` 不再增加，不进行无意义退避重试，客户端查询到安全化的 `error_code`

### Requirement: 进度事件与取消传播
系统 SHALL 持久化有序任务事件（任务内单调 `seq`）并在任务行锁/事务内分配序号；对外提供任务查询与事件 SSE 订阅，先重放已持久化事件（支持 `after_seq`/`Last-Event-ID`）再实时推送新事件，发送心跳并在唯一终态事件后关闭；客户端断开 MUST NOT 影响任务执行，重连按序号续订不丢/不重业务事件。取消请求 SHALL 支持 `queued→cancelled`、`running` 设置 `cancel_requested` 并传播至 worker（worker 在安全点停止并清理），终态后取消幂等；任务进度与结果 SHALL 受租户归属校验，越权返回 `403`/`404`。

#### Scenario: 进度上报与重连续订（正面）
- **WHEN** 客户端订阅运行中任务事件后断开并用已收 seq 重连，直到任务完成
- **THEN** 初次收到已持久化事件及后续阶段进度，重连不重复业务事件、不丢事件，终态发送唯一完成/失败事件后关闭

#### Scenario: 慢订阅者或取消竞争（并发）
- **WHEN** 客户端消费缓慢/断开，或多个取消请求与任务完成同时发生
- **THEN** 慢订阅者不阻塞任务状态机，取消仅合法迁移生效，已完成任务取消幂等返回 `succeeded`，无竞态导致事件序号冲突

#### Scenario: worker 崩溃与租约过期恢复（生命周期）
- **WHEN** worker 在运行中被 `SIGKILL`，`lease_until` 过期后恢复扫描运行
- **THEN** 任务回到 `queued`/`retry`（或达上限 `failed`），新领取者从幂等检查点安全续跑/重算，不重复生成版本，原租约事件可追溯

### Requirement: 无状态幂等 Python worker
系统 SHALL 提供独立镜像的 Python `ingestion-worker`，不持有数据库与 R2 凭证，通过内部短时令牌接口与 deadline 获取租约/输入、发送心跳与提交结果；worker 重启或多实例并发 MUST 安全，同一 `document_version_id` 的解析结果仅由 Go 单事务幂等落库（不可变版本、chunk/资产引用/代际向量）；worker 提交结果 SHALL 校验任务租约与文档版本，过期/重复提交不得覆盖新版本；任务执行输入/输出受限且日志脱敏。

#### Scenario: 多 worker 并行与重启恢复（并发/生命周期）
- **WHEN** 多个无状态 worker 实例并行消费任务，其中部分在提交前重启
- **THEN** 各任务独立完成或按租约恢复，幂等提交只产生一份不可变文档版本，进程退出可优雅排空/释放租约且无 goroutine/子进程泄漏

#### Scenario: 内部令牌失效或伪造提交（安全）
- **WHEN** 缺少/过期/伪造内部令牌，或外部客户端直接调用内部 worker 接口
- **THEN** 接口返回 `401`/`403`，内部接口不经 gateway 暴露，worker 无法访问数据库/R2 凭证
