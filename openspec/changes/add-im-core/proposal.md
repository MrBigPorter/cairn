# Proposal: add-im-core

## Why

IM 首版需要一份跨阶段共享的总设计，沉淀范围、JoyMini 旧设计审计与 Cairn 硬不变量 I1–I12，避免 B1–B7 各阶段重复讨论边界或遗漏旧问题。该总设计不是实现 change：具体行为规格与实现任务按阶段拆分，各自走完整 OpenSpec 流程。

## What Changes

- 维护 IM 总设计文档 [design.md](design.md)，按步骤逐章补充；当前包含第 1 章：范围、JoyMini 旧设计审计与 Cairn 硬不变量，以及第 2–4 章草案（环境分层与 AI 扩展边界、身份与鉴权边界、B2 会话与消息主链边界；第 4 章待人工确认）。
- 不承载实现代码、阶段行为规格或实现任务；阶段实现由以下独立 change 管理：
  - B1 平台地基与身份：[add-im-foundation](../archive/2026-12-21-add-im-foundation/proposal.md)
  - B2 会话与消息主链：[add-im-messaging](../archive/2026-12-24-add-im-messaging/proposal.md)
  - B3 能力策略与配置：[add-im-capability-policy](../archive/2026-12-26-add-im-capability-policy/proposal.md)
  - B4 实时事件：[add-im-realtime](../add-im-realtime/proposal.md)
  - B5 群组与成员：[add-im-groups](../add-im-groups/proposal.md)
  - B6 消息动作与已读：[add-im-message-actions](../add-im-message-actions/proposal.md)
  - B7 附件与语音信令：[add-im-attachments-voice](../add-im-attachments-voice/proposal.md)

## Capabilities

### New Capabilities

（无。总设计不定义能力 delta；能力由 B1–B7 各自声明。）

### Modified Capabilities

（无。）

## Non-Goals

- 不定义阶段级要求、Scenario、测试矩阵或实现任务。
- 不实现代码，不修改、不启动 Python 服务。
- 不替代 `openspec/specs/` 主规格与 `docs/README.md` 权威文档。

## Impact

- 仅规划文档：`openspec/changes/add-im-core/` 与 `docs/changes/README.md`。
- 阶段交付以 B1–B7 change 为准；归档后行为以主 specs 为准。

## References

- IM 总设计：[design.md](design.md)
- 变更台账：[docs/changes/README.md](../../../docs/changes/README.md)
