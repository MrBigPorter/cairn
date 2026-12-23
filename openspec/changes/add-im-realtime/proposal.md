# Proposal: add-im-realtime

## Why

JoyMini 旧设计缺少 IM 专用的持久事件 outbox，实时推送在事务提交后直接发送，进程崩溃或多实例部署时容易丢事件或产生乱序。B4 需要建立与数据库事务绑定的 durable outbox，以及可鉴权、可重连、可按 `seq` 重放的 WS/SSE 实时通道。

## What Changes

- 在业务事务内写入 durable event outbox，提交后由投递器发送；支持多实例并发领取与不重复发送基线。
- 提供 WS/SSE 连接鉴权、会话房间订阅与消息/会话/成员/已读/撤回/typing 等事件。
- 支持断线重连与按会话 `seq` 重放；连接关闭/取消时释放资源且不丢已提交事件。
- 不引入 Redis、外部 MQ；以 PostgreSQL 与进程内投递协作完成。

## Capabilities

### New Capabilities

- `im-realtime`：实时事件订阅、重放与事务性 outbox 投递。

### Modified Capabilities

（无。）

## Non-Goals

- 不实现语音媒体面与信令（B7）、附件上传（B7）、消息动作语义本身（B6）。
- 不实现跨地域推送网关、第三方推送通道或复杂流控后台。
- 不引入 Redis Pub/Sub、Kafka 等新基础设施。

## Impact

- `go/`：实时连接 handler、事件 outbox repository/service、投递 worker 与迁移。
- `contracts/`、`docs/`：SSE/WS 事件契约、数据库与运维文档。
- 遵循 [architecture.md](../../../docs/architecture.md)、[contracts.md](../../../docs/contracts.md)、[testing-standards.md](../../../docs/standards/testing-standards.md)。

## References

- IM 总设计第 1 章：[../add-im-core/design.md](../add-im-core/design.md)
- 前置阶段：[../archive/2026-12-21-add-im-foundation/proposal.md](../archive/2026-12-21-add-im-foundation/proposal.md)、[../add-im-messaging/proposal.md](../archive/2026-12-24-add-im-messaging/proposal.md)
