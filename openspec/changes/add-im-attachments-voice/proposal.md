# Proposal: add-im-attachments-voice

## Why

IM 首版需要支持图片/音频/视频/文件消息引用的上传 token 与附件元数据，以及语音通话的信令交换；平台不承载媒体存储与 RTC 媒体面。JoyMini 旧设计把业务身份与通话耦合，B7 需要把附件与语音信令作为通用能力，由能力策略控制开关，且服务端校验权限与租户边界。

## What Changes

- 附件能力：上传 token 发放、附件元数据登记与消息引用；对象存储通过适配器外接，平台只保存引用与元数据。
- 语音信令：ICE 配置与通话 invite/accept/reject/cancel/ICE/end/wake-up 信令；是否允许语音由能力策略控制；媒体面走 WebRTC 或外部 RTC。
- 信令与附件操作的服务端鉴权、成员校验、幂等与状态机约束。

## Capabilities

### New Capabilities

- `im-attachments`：上传 token、附件元数据与消息引用。
- `im-voice-signaling`：语音通话信令与 ICE 配置，受能力策略控制。

### Modified Capabilities

（无。B3 能力策略与 B4 事件 outbox 被复用，不改变其契约。）

## Non-Goals

- 不实现媒体存储、转码、CDN 或 RTC 媒体面/信令服务器产品本身（媒体走 WebRTC 或外部 RTC）。
- 不实现 AI 语音、ASR/TTS 或音频内容分析。
- 不拥有业务数据，不修改 Python 服务。

## Impact

- `go/`：附件 token/元数据、语音信令 handler/service/domain/repository 与迁移。
- `contracts/`、`docs/`：附件与语音信令契约、数据库、安全与环境文档。
- 遵循 [architecture.md](../../../docs/architecture.md)、[contracts.md](../../../docs/contracts.md)。

## References

- IM 总设计第 1 章：[../add-im-core/design.md](../add-im-core/design.md)
- 前置阶段：[../archive/2026-12-21-add-im-foundation/proposal.md](../archive/2026-12-21-add-im-foundation/proposal.md)、[../add-im-messaging/proposal.md](../archive/2026-12-24-add-im-messaging/proposal.md)、[../archive/2026-12-26-add-im-capability-policy/proposal.md](../archive/2026-12-26-add-im-capability-policy/proposal.md)、[../add-im-realtime/proposal.md](../add-im-realtime/proposal.md)
