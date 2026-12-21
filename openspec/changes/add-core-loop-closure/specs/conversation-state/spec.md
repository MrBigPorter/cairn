## Purpose

为 Agent 对话提供服务端持久化的会话状态与可靠消息生命周期：Go 网关作为唯一写者把 session、消息、事件与幂等键存入其独占的 PostgreSQL 17 数据库 `cairn_gateway`（GORM v2 统一业务 SQL/事务、golang-migrate 版本化迁移；pgx 仅平台驱动/连接池细节），保证顺序、幂等、取消落库、并发回合互斥与重启恢复，让无状态流式对话升级为可恢复、可审计的完整闭环。

## ADDED Requirements

### Requirement: 会话与消息持久化
系统 SHALL 在 Go 网关独占的 PostgreSQL 17 数据库（`cairn_gateway`，独立迁移目录与迁移/运行时角色）中持久化会话、消息与消息事件；Python 服务 MUST NOT 直连数据库，其他 Go 服务 MUST NOT 读写该库。标识使用 UUIDv7/带前缀 ID，时间使用 `TIMESTAMPTZ` 存 UTC，JSONB 仅存明确 schema 的元数据。每条消息记录状态、角色、内容/错误码与创建/更新时间，状态限于 `streaming`、`done`、`cancelled`、`error`。

#### Scenario: 正常创建会话并完成一轮对话（正面）
- **WHEN** 客户端以有效 principal 创建会话并发送一条用户消息，模型正常返回
- **THEN** 系统持久化用户消息（`done`）、助手消息（`done`）及其事件，消息包含正确角色与内容，且重启服务后查询会话仍返回同一记录

#### Scenario: 非法状态迁移被拒绝（反面）
- **WHEN** 代码或请求试图把消息从 `done` 改为 `streaming` 或写入未知状态
- **THEN** 领域层返回冲突/校验错误，数据库记录不被修改

#### Scenario: 跨服务越权访问数据库（对抗）
- **WHEN** 检查 Python 配置/代码或 toolservice/ragservice 的 SQL，尝试直连、跨库查询或写入 gateway 的 PostgreSQL 数据库
- **THEN** 架构/配置/权限检查失败（库角色/连接串隔离，无跨服务 SQL），Python 与其他服务只能通过 Go 契约读写状态

#### Scenario: 服务重启后状态不丢失（补充）
- **WHEN** 服务完成若干会话后收到 SIGTERM 正常重启
- **THEN** 已提交的消息、事件、审批与幂等记录完整保留，未完成流被标记为 `cancelled` 或 `error` 而不是永久 `streaming`

### Requirement: 消息顺序与回合锁
系统 SHALL 为每个会话维护单调递增 `seq`，SSE 事件与持久化消息按同一顺序编号；同一会话同一时刻 SHALL 只允许一个进行中的回合，并发回合返回 `409 CONFLICT`。

#### Scenario: 事件顺序连续（正面）
- **WHEN** 一轮对话产生多个流式事件与工具事件
- **THEN** 客户端收到的事件 `seq` 严格递增且无跳号，持久化事件顺序与客户端一致

#### Scenario: 同会话并发请求（反面）
- **WHEN** 客户端在上一回合尚未结束时用同一 session 发起新回合
- **THEN** 系统返回 `409 CONFLICT`（或明确的会话忙冲突），不交错写入两条助手消息

#### Scenario: 并发竞争压力（对抗）
- **WHEN** 多个客户端并发同时向同一会话发送大量请求
- **THEN** 最多一个回合获得锁，其余全部得到冲突响应，数据库无重复 `seq` 或半写消息

#### Scenario: 跨会话并行（补充）
- **WHEN** 不同会话同时发起对话
- **THEN** 两个回合可并行推进且各自的 `seq` 独立递增

### Requirement: 消息生命周期与取消
系统 SHALL 在流开始后把助手消息初始化为 `streaming`，按结果迁移为 `done`、`cancelled`（客户端断开、取消或服务退出）或 `error`（上游/工具/内部失败）；取消与错误 MUST 落库并记录原因码，且客户端断开 MUST 传播取消到 Python 与工具调用。

#### Scenario: 客户端中途断开（反面）
- **WHEN** 客户端在流式输出期间关闭连接
- **THEN** 网关取消上游请求，助手消息以 `cancelled` 落库并记录取消原因，不再产生新的模型/工具调用

#### Scenario: 上游流中断后错误落库（反面）
- **WHEN** Python 上游在流中异常断开或返回错误事件
- **THEN** 助手消息以 `error` 落库并保存错误码，客户端收到 SSE `error` 事件（若连接仍可写）

#### Scenario: 超时与连接抖动（补充）
- **WHEN** 流因空闲超时或网关 deadline 到期被终止
- **THEN** 消息状态为 `error` 且错误码为 `UPSTREAM_TIMEOUT` 或 `CANCELLED` 对应码，数据库留痕可查

### Requirement: 请求幂等与会话查询
系统 SHALL 对带 `Idempotency-Key` 的会话消息请求提供幂等语义：同 key 同请求体重放返回原结果/同一完成信息而不重复生成；同 key 不同请求体返回 `409 CONFLICT`。系统 SHALL 提供查询会话消息与状态的接口，返回按 `seq` 排序的持久化结果。

#### Scenario: 幂等重放（正面）
- **WHEN** 客户端以同一 `Idempotency-Key` 重复提交完全相同的消息请求
- **THEN** 仅执行一次模型/工具调用，重放响应标记为重放并返回原结果

#### Scenario: 幂等键冲突（对抗）
- **WHEN** 客户端复用同一 `Idempotency-Key` 但修改了消息内容或参数
- **THEN** 系统返回 `409 CONFLICT`，不覆盖原结果也不执行新请求

#### Scenario: 崩溃后幂等恢复（补充）
- **WHEN** 服务在写入结果后、返回客户端前崩溃并重启，客户端用原 key 重试
- **THEN** 系统返回已持久化的结果而不重复副作用
