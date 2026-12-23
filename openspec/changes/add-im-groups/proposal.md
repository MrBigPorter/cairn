# Proposal: add-im-groups

## Why

B2 提供会话与消息最小主链后，群聊还需要完整的成员与角色生命周期、入群审批、公告、禁言与搜索能力。JoyMini 早期群角色与成员状态、禁言校验不完整，B5 需要由服务端统一校验并确保角色变更与权限边界可测。

## What Changes

- 群成员与角色：OWNER/ADMIN/MEMBER 及显式成员状态；邀请、入群审批、退群、踢人、群主转让、解散。
- 群公告、个人禁言/全员禁言、群搜索与用户搜索。
- 会话核心补全：群聊会话的创建/列表/详情与成员可见性在完整成员模型下的行为。
- 成员与角色变更的服务端权限校验、并发与事务保护。

## Capabilities

### New Capabilities

- `im-groups`：群组、成员与角色生命周期及搜索。

### Modified Capabilities

（无。B2 的消息与会话主链契约保持；本阶段接入完整成员/角色校验。）

## Non-Goals

- 不实现好友关系、客服队列/坐席工作台/SLA（总设计默认排除/待确认）。
- 不实现消息动作、实时投递、附件、语音或能力策略管理后台（分别在 B3/B4/B6/B7）。
- 不拥有业务数据。

## Impact

- `go/`：群组成员/角色/审批/公告/禁言 handler/service/domain/repository 与迁移。
- `contracts/`、`docs/`：群管理接口契约、数据库与安全文档。
- 遵循 [architecture.md](../../../docs/architecture.md)、[contracts.md](../../../docs/contracts.md)。

## References

- IM 总设计第 1 章：[../add-im-core/design.md](../add-im-core/design.md)
- 前置阶段：[../archive/2026-12-21-add-im-foundation/proposal.md](../archive/2026-12-21-add-im-foundation/proposal.md)、[../add-im-messaging/proposal.md](../archive/2026-12-24-add-im-messaging/proposal.md)
