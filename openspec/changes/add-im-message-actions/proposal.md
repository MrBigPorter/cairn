# Proposal: add-im-message-actions

## Why

JoyMini 旧设计撤回直接改原消息、转发循环吞错且每次生成新 UUID、已读游标可回退且清空历史未反映在未读语义中。B6 需要在不可变消息模型上以独立动作记录实现撤回/删除/清空/转发/已读，并建立单调游标、加入边界与清空边界。

## What Changes

- 消息动作：撤回、隐藏删除、清空历史、转发，均以独立记录表达，保持原消息不可变；服务端校验权限、幂等与错误处理。
- 已读/未读与群已读回执；已读游标单调，新成员按加入边界计算，清空历史反映到未读语义。
- 会话个人设置：置顶/免打扰与个人会话设置。

## Capabilities

### New Capabilities

- `im-message-actions`：消息动作、已读/未读与会话个人设置。

### Modified Capabilities

（无。B2 消息不可变与幂等发送契约保持，本阶段增加独立动作与读取边界。）

## Non-Goals

- 不改变消息内容不可变原则，不实现硬删除。
- 不实现语音、附件、群管理或实时事件基础设施（分别在 B7/B5/B4）。
- 不拥有业务数据。

## Impact

- `go/`：消息动作、已读游标、个人设置相关 handler/service/domain/repository 与迁移。
- `contracts/`、`docs/`：动作与已读契约、数据库与测试文档。
- 遵循 [architecture.md](../../../docs/architecture.md)、[contracts.md](../../../docs/contracts.md)。

## References

- IM 总设计第 1 章：[../add-im-core/design.md](../add-im-core/design.md)
- 前置阶段：[../add-im-messaging/proposal.md](../archive/2026-12-24-add-im-messaging/proposal.md)、[../add-im-groups/proposal.md](../add-im-groups/proposal.md)
