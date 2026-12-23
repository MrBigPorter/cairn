# Proposal: add-im-capability-policy

## Why

JoyMini 旧设计把人工专用、Bot/语音等能力靠硬编码与身份魔法字符串表达，无法按 app、角色、会话类型与功能模块配置和收敛。B3 需要建立版本化、可审计、由服务端强制执行的能力策略，使“仅人工”“启用语音”“某 app 关闭某功能”等规则不依赖客户端自觉。

## What Changes

- 定义 app + role + conversation type + feature 维度的能力开关与限制模型。
- 策略版本化与审计：策略变更可追溯，读取与判定使用明确版本。
- 在消息发送、会话与后续实时/附件/语音入口统一执行服务端策略判定，拒绝时返回契约错误且不产生副作用。
- 提供人工专用与语音开关等示例策略及配置校验。

## Capabilities

### New Capabilities

- `im-capability-policy`：能力策略模型、版本审计与服务端强制执行。

### Modified Capabilities

（无。B2 的成员/禁言校验保持；本阶段接入策略判定但不改变其行为契约。）

## Non-Goals

- 不做低代码配置后台、管理控制台 UI 与完整多租户 RBAC。
- 不实现语音媒体面、附件存储或实时投递本身（分别在 B4/B7）。
- 不实现 AI 能力开关对应的 LLM 调度（AI 后续阶段）。

## Impact

- `go/`：策略 domain/service/repository、判定接入点与迁移。
- `contracts/`、`docs/`：策略接口与错误契约、数据库与安全文档。
- 遵循 [architecture.md](../../../docs/architecture.md)、[contracts.md](../../../docs/contracts.md)。

## References

- IM 总设计第 1 章：[../add-im-core/design.md](../add-im-core/design.md)
- 依赖阶段：[../archive/2026-12-21-add-im-foundation/proposal.md](../archive/2026-12-21-add-im-foundation/proposal.md)、[../add-im-messaging/proposal.md](../archive/2026-12-24-add-im-messaging/proposal.md)
