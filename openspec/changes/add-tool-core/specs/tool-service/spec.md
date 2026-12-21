# Spec Delta

## Purpose

定义 Go 工具执行服务（toolservice）的对外契约、工具白名单与参数校验、PostgreSQL 17 数据访问与迁移、幂等与过载控制、安全边界和审计行为，使工具执行从 Python 本地逻辑变成可控的独立服务。

## ADDED Requirements

### Requirement: 工具执行 API 与严格入参校验

toolservice SHALL 提供 `POST /v1/tools/{name}`，仅允许配置白名单内的工具；请求体 MUST 为 `{"arguments": {...}}` 且满足该工具的参数 schema。未知工具 MUST 返回 `404 NOT_FOUND`，参数类型/必填/额外字段不合法 MUST 返回 `400 INVALID_REQUEST`，错误体 MUST 使用统一 envelope 并带 `request_id`。

#### Scenario: 合法工具调用成功（正面）
- **WHEN** 客户端调用白名单工具 `calculator` 并传入 `{"arguments":{"expression":"2+3"}}`
- **THEN** 服务返回 `200`，响应包含 `result`、`tool`、`request_id`，并写入一条工具审计记录

#### Scenario: 未知工具或非法参数（反面）
- **WHEN** 请求未知工具名，或 `arguments` 缺少必填字段、类型错误、包含未知字段
- **THEN** 分别返回 `404 NOT_FOUND` 或 `400 INVALID_REQUEST`，不执行任何工具逻辑，不泄露内部路径/堆栈

#### Scenario: 超大或畸形请求体（对抗）
- **WHEN** 请求体超过配置上限，或是非法 JSON、深层嵌套/超大字符串
- **THEN** 服务返回 `413 PAYLOAD_TOO_LARGE` 或 `400 INVALID_REQUEST`，不崩溃、不耗尽内存，记录安全日志

#### Scenario: 路径与服务暴露边界（对抗）
- **WHEN** 外部请求尝试访问 toolservice 非工具接口，或伪造内部 principal/deadline 头
- **THEN** 服务按鉴权/路由规则拒绝或忽略伪造值，不暴露内部管理接口与堆栈

### Requirement: 幂等键与并发/限流控制

toolservice SHALL 支持 `X-Idempotency-Key`：同一 key 重放 MUST 返回首次成功或失败的同一结果且不重复执行副作用；同一 key 搭配不同工具或参数 MUST 返回 `409 CONFLICT`；并发重复请求 MUST 保证最多一次实际执行或返回一致结果/冲突。服务 MUST 执行并发上限与限流，过载时返回可重试的 `429 RATE_LIMITED` 或 `503 SERVICE_UNAVAILABLE`，不得无界排队。

#### Scenario: 幂等重放不重复副作用（正面）
- **WHEN** 客户端用相同 `X-Idempotency-Key` 与相同请求连续调用两次有副作用的工具
- **THEN** 两次返回相同结果，`Idempotent-Replayed: true` 出现在重放响应，审计/业务数据只变更一次

#### Scenario: 幂等键冲突与并发重放（对抗）
- **WHEN** 两个并发请求使用同一 key 但参数不同，或同时到达
- **THEN** 不同参数请求返回 `409 CONFLICT`；相同参数并发请求最多执行一次，其余等待/返回同一结果或冲突，数据保持一致

#### Scenario: 过载限流（反面）
- **WHEN** 并发请求超过配置的并发上限或限流窗口
- **THEN** 超限请求快速返回 `429 RATE_LIMITED`（retryable=true）或 `503 SERVICE_UNAVAILABLE`，不阻塞已有请求直到全部超时，服务保持可用

#### Scenario: 工具执行超时与取消（补充）
- **WHEN** 工具执行时间超过 `X-Deadline`/服务超时，或调用方断开连接
- **THEN** toolservice 通过请求上下文中止数据库/HTTP 操作，返回超时错误或立即停止，不留下悬挂事务或后台任务

### Requirement: 受限工具后端与数据访问安全

toolservice SHALL 通过 repository 执行 PostgreSQL 17 查询与文件索引访问（GORM v2 模型与同事务参数化 Raw/Exec/Clauses（复杂/锁 SQL），pgx 仅平台驱动实现细节；运行于独立数据库 `cairn_toolservice`，禁止跨服务 SQL），仅使用参数化 SQL；文件读取 MUST 限制在配置根目录内并拒绝路径穿越；`http_get` 类工具 MUST 执行 SSRF 防护（仅允许配置协议/主机，拒绝内网、回环、链路本地与云元数据地址）；工具级权限 MUST 基于可信网关透传的 principal 校验。

#### Scenario: 合成业务数据查询（正面）
- **WHEN** 模型调用 `search_docs` 查询预置合成文档索引
- **THEN** 服务通过参数化查询返回匹配的合成文档片段，不读取真实公司数据或仓库外文件

#### Scenario: 路径穿越与 SSRF（对抗）
- **WHEN** `read_file` 参数包含 `../`、绝对路径或符号链接逃逸，或 `http_get` 请求 `127.0.0.1`、内网段、云元数据地址、非允许协议
- **THEN** 工具调用被拒绝并返回结构化错误，不读取目标文件、不发起网络请求，记录安全审计

#### Scenario: 无权限调用工具（对抗）
- **WHEN** principal 缺少某工具的授权
- **THEN** 返回 `403 FORBIDDEN` 或结构化工具错误，不执行工具逻辑，审计记录拒绝原因但不记录敏感参数

#### Scenario: 数据库错误翻译（反面）
- **WHEN** PostgreSQL 连接失败、唯一冲突（`23505`）、序列化失败/死锁（`40001`/`40P01`）或 migration 未执行
- **THEN** repository 将错误翻译为领域/状态错误（`CONFLICT`/有界重试/`SERVICE_UNAVAILABLE`），`/ready` 返回未就绪，对外响应不包含驱动原文、SQL 或 SQL 参数

### Requirement: 工具审计与安全日志

toolservice SHALL 为每次工具调用写入审计记录与结构化日志：至少包含 `req_id`、`session_id`（有则）、principal、工具名、状态、耗时、`attempt`、错误码与参数摘要（脱敏/哈希）；MUST NOT 记录密钥、token、完整敏感参数或 PII。审计写入失败不得导致工具结果被静默忽略，需记录 ERROR 并保持可追踪。

#### Scenario: 审计记录可追踪（补充）
- **WHEN** 一次工具调用成功或失败
- **THEN** 审计表与日志均记录同一 `req_id`、工具名、状态、耗时与错误码，可按 `req_id` 查询，且不包含测试密钥/PII 标记

#### Scenario: 日志脱敏（对抗）
- **WHEN** 工具参数或错误信息中包含形似 API key、token、密码或 PII 的内容
- **THEN** 日志与审计只记录脱敏摘要或哈希，响应错误体不包含原文

### Requirement: 数据存储 migration 与可恢复基线

toolservice SHALL 通过 golang-migrate 版本化 SQL + embed 管理 PostgreSQL 17 schema（迁移文件合并后不可修改、向前追加、expand-contract 兼容 N-1 应用；迁移角色与运行时角色分离，运行时无 DDL 权限），启动前 MUST 校验 schema 版本与必需扩展，迁移 MUST 可重复执行且不留半迁移状态（失败 fail-fast/dirty 处理）；备份恢复使用版本匹配的 `pg_dump`/`pg_restore`，恢复后工具索引与幂等记录 MUST 保持一致；seed/reset 命令 MUST 仅允许非 `prod` 环境执行。

#### Scenario: 空库与重复迁移（补充）
- **WHEN** 空 PostgreSQL 17 数据库启动服务，或同一数据库重复执行 migration
- **THEN** `schema_migrations` 记录完整，重复执行无错误、不重复建表/清空数据，必需扩展可校验，`/ready` 通过

#### Scenario: 备份恢复后工具可用（补充）
- **WHEN** 按 runbook 用 `pg_dump`/`pg_restore` 备份并恢复 PostgreSQL 数据库后重启 toolservice
- **THEN** 工具可查询恢复后的数据，幂等键仍生效，`/ready` 通过，演练结果记录到测试报告

#### Scenario: schema 版本不兼容或迁移失败（反面）
- **WHEN** 服务启动时数据库 schema 版本低于/高于要求，或迁移中途失败进入 dirty 状态
- **THEN** 服务 fail-fast 不进入监听（或 `/ready` 返回 503 安全状态），日志记录迁移版本与失败原因但不输出 DSN/密钥，不留下半套 schema

#### Scenario: prod 禁止 seed/reset（对抗）
- **WHEN** 在 `APP_ENV=prod` 下执行 seed 或 reset 命令
- **THEN** 命令拒绝执行并返回安全错误，不修改任何数据
